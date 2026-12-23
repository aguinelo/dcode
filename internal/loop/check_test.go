package loop

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
)

const wantsOK = "echo looking for ok; test -f ok"

func checkedBy(command string) Config {
	return Config{Check: true, Mode: policy.ModeFullAccess, Criterion: Criterion{Name: command, Command: command}}
}

// answering runs a turn, giving each question the next answer.
func (b *bench) answering(text string, yes ...bool) []protocol.Event {
	b.t.Helper()
	b.submit(text)
	var all []protocol.Event
	for _, y := range yes {
		events := b.until(protocol.EventApprovalRequired)
		all = append(all, events...)
		q := payload[protocol.ApprovalRequest](b.t, events[len(events)-1])
		decision := protocol.DecisionDeny
		if y {
			decision = protocol.DecisionAllow
		}
		if err := b.session.Resolve(q.ApprovalID, decision); err != nil {
			b.t.Fatal(err)
		}
	}
	return append(all, b.until(protocol.EventTurnCompleted)...)
}

func checks(t *testing.T, events []protocol.Event) (all []protocol.DoneChecked) {
	for _, e := range events {
		if e.Type == protocol.EventDoneChecked {
			all = append(all, payload[protocol.DoneChecked](t, e))
		}
	}
	return all
}

func asked(events []protocol.Event) (n int) {
	for _, e := range events {
		if e.Type == protocol.EventApprovalRequired {
			n++
		}
	}
	return n
}

func writes(id, name string) []provider.StreamEvent {
	return answer(calls(id, "write", in{"path": name, "content": "x"}), done(id))
}

func runs(id, command string) []provider.StreamEvent {
	return answer(calls(id, "bash", in{"command": command}), done(id))
}

func says(s string) []provider.StreamEvent { return answer(text(s), done(s)) }

// last is what the model read last before its nth answer.
func (s *script) last(n int) string {
	m := s.requests[n].Messages
	return m[len(m)-1].Text
}

func TestCheck_AFailureGoesBackUntilItPasses(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{writes("1", "a"), says("done"), writes("2", "ok"), says("fixed")}}
	b := newBenchWith(t, s, checkedBy(wantsOK))
	events := b.turn("go")
	if got := reason(t, events); got != protocol.ReasonDone {
		t.Errorf("ended by %s", got)
	}
	got := checks(t, events)
	if len(got) != 2 || !slices.Equal(got[0].Unmet, []string{wantsOK}) || got[0].Moved != "first" || got[0].Cycle != 1 ||
		!slices.Equal(got[1].Met, []string{wantsOK}) || got[1].Moved != "forward" || got[1].Cycle != 2 || got[1].Reminder != "" {
		t.Fatalf("got %+v", got)
	}
	told := s.last(2)
	for _, part := range []string{"<reminder>", wantsOK, "looking for ok", "exit code 1", "Do not weaken"} {
		if !strings.Contains(told, part) {
			t.Errorf("the model did not read %q in %s", part, told)
		}
	}
	// What was sent stays as it was: the provider's cache depends on it.
	if again := s.requests[3].Messages; again[len(s.requests[2].Messages)-1].Text != told {
		t.Error("the reminder changed or went away")
	}
}

func TestCheck_WithoutProgressTheTurnSaysSo(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{writes("1", "a"), says("done"), says("done!"), says("I cannot")}}
	b := newBenchWith(t, s, checkedBy(wantsOK))
	events := b.turn("go")
	if got := reason(t, events); got != protocol.ReasonIncomplete {
		t.Errorf("ended by %s", got)
	}
	got := checks(t, events)
	if len(got) != 3 || got[1].Moved != "stalled" || got[2].Stall != 2 || got[2].StallLimit != 2 || got[2].Reminder != "" || !strings.Contains(got[2].Output, "exit code 1") {
		t.Errorf("got %+v", got)
	}
	s.answers = [][]provider.StreamEvent{says("because")}
	if events := b.turn("why?"); reason(t, events) != protocol.ReasonDone || len(checks(t, events)) != 0 {
		t.Error("a question after it is checked again")
	}
}

func TestCheck_OnlyAChangeIsChecked(t *testing.T) {
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{answer(calls("1", "read", in{"path": "a"}), done("1")), says("it says x")}}, checkedBy("false"))
	b.write("a", "x")
	if events := b.turn("read"); reason(t, events) != protocol.ReasonDone || len(checks(t, events)) != 0 {
		t.Errorf("got %s", kinds(events))
	}
}

func TestCheck_WhatCannotRunIsSaidOnce(t *testing.T) {
	for _, c := range []struct {
		name, command string
		answers       []bool
		says          string
		unavailable   int
	}{
		{"no command", "", nil, "no command", 0},
		{"a no", "rm -rf nothing", []bool{false}, "did not allow", 1},
		{"a command that does not exist", "no-such-command-here", nil, "could not run", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &script{answers: [][]provider.StreamEvent{writes("1", "a"), says("done"), says("nothing was checked")}}
			events := newBenchWith(t, s, checkedBy(c.command)).answering("go", c.answers...)
			got := checks(t, events)
			if reason(t, events) != protocol.ReasonUnverified || len(got) != 1 || len(got[0].Unavailable) != c.unavailable || len(got[0].Unmet) != 0 {
				t.Errorf("ended by %s after %+v", reason(t, events), got)
			}
			if len(s.requests) != 3 || !strings.Contains(s.last(2), c.says) {
				t.Errorf("after %d calls the model read %q", len(s.requests), s.last(len(s.requests)-1))
			}
		})
	}
}

func TestCheck_TheModelCanRunItItself(t *testing.T) {
	const counted = "echo x >> runs; " + wantsOK
	for _, c := range []struct {
		name    string
		answers [][]provider.StreamEvent
		checks  int
		runs    int
	}{
		{"it passed", [][]provider.StreamEvent{writes("1", "ok"), runs("2", " "+counted+"\n"), says("done")}, 1, 1},
		{"it failed, and does not run twice", [][]provider.StreamEvent{writes("1", "a"), runs("2", counted), says("done"), writes("3", "ok"), says("fixed")}, 2, 2},
		{"a change came after it", [][]provider.StreamEvent{writes("1", "ok"), runs("2", counted), writes("3", "b"), says("done")}, 2, 2},
		{"it passed, and nothing changed after", [][]provider.StreamEvent{writes("1", "ok"), runs("2", counted), runs("3", "true"), says("done")}, 1, 1},
		{"another command is not it", [][]provider.StreamEvent{writes("1", "ok"), runs("2", "true"), says("done")}, 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBenchWith(t, &script{answers: c.answers}, checkedBy(counted))
			events := b.turn("go")
			if asked(events) != 0 || len(checks(t, events)) != c.checks || reason(t, events) != protocol.ReasonDone {
				t.Errorf("%d questions, %+v, %s", asked(events), checks(t, events), reason(t, events))
			}
			if data, _ := os.ReadFile(filepath.Join(b.workspace, "runs")); strings.Count(string(data), "x") != c.runs {
				t.Errorf("ran %d times, not %d", strings.Count(string(data), "x"), c.runs)
			}
		})
	}
}

func TestCheck_AChangeByACommandCounts(t *testing.T) {
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{runs("1", "echo x > ok"), says("done")}}, checkedBy(wantsOK))
	if out, err := exec.Command("git", "-C", b.workspace, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if events := b.turn("go"); len(checks(t, events)) != 1 || reason(t, events) != protocol.ReasonDone {
		t.Errorf("got %s", kinds(events))
	}
}

func TestCheck_AnInterruptedTurnIsCheckedInTheNext(t *testing.T) {
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{writes("1", "ok"), says("done"), says("going on")}}, checkedBy("rm -rf nothing; "+wantsOK))
	b.submit("go")
	b.until(protocol.EventApprovalRequired)
	b.session.Interrupt()
	if events := b.until(protocol.EventTurnCompleted); reason(t, events) != protocol.ReasonInterrupted || len(checks(t, events)) != 0 {
		t.Errorf("got %s", kinds(events))
	}
	if events := b.answering("continue", true); len(checks(t, events)) != 1 || reason(t, events) != protocol.ReasonDone {
		t.Errorf("got %s", kinds(events))
	}
}

func TestCheck_WhatPassedCanGetWorse(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{writes("1", "a"), runs("2", "test ! -f b"), writes("3", "b"), says("done"), says("no")}}
	events := newBenchWith(t, s, checkedBy("test ! -f b")).turn("go")
	got := checks(t, events)
	if len(got) != 3 || got[0].Moved != "first" || got[1].Moved != "backward" || got[2].Moved != "stalled" || reason(t, events) != protocol.ReasonIncomplete {
		t.Errorf("%s after %+v", reason(t, events), got)
	}
}

func TestCheck_Off(t *testing.T) {
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{writes("1", "a"), says("done")}}, Config{})
	if events := b.turn("go"); reason(t, events) != protocol.ReasonDone || len(checks(t, events)) != 0 {
		t.Errorf("got %s", kinds(events))
	}
}
