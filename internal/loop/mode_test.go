package loop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
)

func (b *bench) mode(name string) {
	b.t.Helper()
	if err := b.session.SetMode(name); err != nil {
		b.t.Fatal(err)
	}
}

func TestMode_PlanChangesNothingAndDoesNotAsk(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{answer(
		calls("1", "write", in{"path": "a", "content": "x"}),
		calls("2", "bash", in{"command": "echo x > b"}),
		calls("3", "bash", in{"command": "echo x > c", "access": "full"}),
		calls("4", "bash", in{"command": "echo x", "access": "network"}),
		calls("5", "read", in{"path": "there"}), done("1")), says("a plan")}}
	b := newBenchWith(t, s, inSandbox(t, checkedBy(wantsOK)))
	b.write("there", "seen")
	b.mode("plan")
	events := b.turn("go")
	r := results(t, events)
	if asked(events) != 0 || len(checks(t, events)) != 0 || reason(t, events) != protocol.ReasonDone {
		t.Errorf("got %s", kinds(events))
	}
	for i, says := range []string{"only reads", "only reads", "only reads", "only reads", "seen"} {
		if !strings.Contains(r[i].Output, says) {
			t.Errorf("result %d: %+v", i, r[i])
		}
	}
	for _, name := range []string{"a", "b", "c"} {
		if _, err := os.Stat(filepath.Join(b.workspace, name)); err == nil {
			t.Errorf("%s was written", name)
		}
	}
	if system := s.requests[0].Messages[0].Text; !strings.Contains(system, "This session only reads") {
		t.Errorf("the model is told %q", system)
	}
}

func TestMode_AutoAsksOnlyWhatARuleDoes(t *testing.T) {
	made := filepath.Join(t.TempDir(), "made")
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{answer(
		calls("1", "bash", in{"command": "echo x > " + made, "access": "network"}),
		calls("2", "bash", in{"command": "rm -rf nothing"}), done("1")), says("done")}}, Config{Mode: policy.ModeFullAccess})
	events := b.answering("go", false)
	if r := results(t, events); !r[0].OK || r[1].OK || asked(events) != 1 {
		t.Errorf("asked %d times, %+v", asked(events), r)
	}
	if _, err := os.Stat(made); err != nil {
		t.Error(err)
	}
}

// What was sent stays as it was, and the model is told once.
func TestMode_AChangeIsToldToTheModel(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{says("1"), says("2"), says("3")}}
	b := newBenchWith(t, s, Config{Mode: policy.ModeFullAccess})
	b.turn("one")
	b.mode("plan")
	b.turn("two")
	b.turn("three")
	first, second, third := s.requests[0].Messages, s.requests[1].Messages, s.requests[2].Messages
	if first[0].Text != second[0].Text || !strings.Contains(first[0].Text, "Nothing holds") {
		t.Error("the prompt changed")
	}
	if got := second[len(second)-1].Text; !strings.Contains(got, "<reminder>") || !strings.Contains(got, "only reads") || !strings.HasSuffix(got, "two") {
		t.Errorf("the model reads %q", got)
	}
	if third[len(second)-1].Text != second[len(second)-1].Text || third[len(third)-1].Text != "three" {
		t.Errorf("then it reads %+v", third)
	}
}

func TestMode_HoldsTheNextCallOfARunningTurn(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{
		answer(calls("1", "bash", in{"command": "rm -rf nothing"}), calls("2", "write", in{"path": "a", "content": "x"}), done("1")), says("done"),
	}}
	b := newBenchWith(t, s, Config{Mode: policy.ModeFullAccess})
	b.submit("go")
	asked := b.until(protocol.EventApprovalRequired)
	b.mode("plan")
	if err := b.session.Resolve(payload[protocol.ApprovalRequest](t, asked[len(asked)-1]).ApprovalID, protocol.DecisionDeny); err != nil {
		t.Fatal(err)
	}
	if r := results(t, b.until(protocol.EventTurnCompleted)); r[1].OK || !strings.Contains(r[1].Output, "only reads") {
		t.Errorf("results %+v", r)
	}
}
