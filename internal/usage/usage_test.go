package usage

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

var clock = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

// log builds the events of a session, each a second after the one before.
type log struct {
	t      *testing.T
	at     time.Time
	events []protocol.Event
}

func newLog(t *testing.T, id, workspace, model string) *log {
	l := &log{t: t, at: clock}
	return l.add(protocol.EventSessionCreated, protocol.Session{ID: id, Workspace: workspace, Model: model})
}

func (l *log) add(typ protocol.EventType, v any) *log {
	l.t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		l.t.Fatal(err)
	}
	l.events = append(l.events, protocol.Event{Seq: uint64(len(l.events) + 1), Type: typ, At: l.at, Payload: raw})
	l.at = l.at.Add(time.Second)
	return l
}

func (l *log) wait(d time.Duration) *log { l.at = l.at.Add(d); return l }

func (l *log) start(text string) *log {
	return l.add(protocol.EventTurnStarted, protocol.TurnStarted{TurnID: "t", Text: text})
}

func (l *log) say() *log { return l.add(protocol.EventMessageDelta, protocol.MessageDelta{Text: "x"}) }

func (l *log) end(reason string) *log {
	return l.add(protocol.EventTurnCompleted, protocol.TurnCompleted{TurnID: "t", Reason: reason})
}

func (l *log) used(model string, in, out, read, write int) *log {
	return l.add(protocol.EventModelCalled, protocol.ModelCalled{Model: model, Usage: &protocol.Usage{
		InputTokens: in, OutputTokens: out, CacheReadTokens: read, CacheWriteTokens: write,
	}})
}

func (l *log) lost(model string) *log {
	return l.add(protocol.EventModelCalled, protocol.ModelCalled{Model: model})
}

func (l *log) judge(v protocol.Verdict) *log {
	return l.add(protocol.EventSessionVerdict, protocol.VerdictGiven{Verdict: v})
}

func (l *log) note(text string) *log {
	return l.add(protocol.EventSessionNote, protocol.Note{Text: text})
}

func (l *log) read(since time.Time) Conversation {
	l.t.Helper()
	c, err := Read(l.events, since)
	if err != nil {
		l.t.Fatal(err)
	}
	return c
}

func TestCost(t *testing.T) {
	for _, c := range []struct {
		model string
		use   protocol.Usage
		want  Nano
		known bool
	}{
		// 1000 x $4 + 500 x $20 + 20000 x $0.20 + 3000 x $5, per million = $0.033
		{"claude-opus-5-6", protocol.Usage{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 20000, CacheWriteTokens: 3000}, 33_000_000, true},
		{"claude-haiku-5-5", protocol.Usage{InputTokens: 1, OutputTokens: 1, CacheReadTokens: 99_999}, 100 + 500 + 999_990, true},
		{"claude-haiku-5-5", protocol.Usage{InputTokens: 1, OutputTokens: 1, CacheReadTokens: 100_000}, 500 + 2_500 + 5_000_000, true},
		{"claude-opus-5-6-turbo", protocol.Usage{InputTokens: 9}, 0, false},
	} {
		got, known := Cost(c.model, c.use)
		if got != c.want || known != c.known {
			t.Errorf("%s %+v = %d, %v; want %d, %v", c.model, c.use, got, known, c.want, c.known)
		}
	}
}

func TestRead_AddsTurnsUp(t *testing.T) {
	c := newLog(t, "s", "/w", "claude-opus-5-6").
		start("fix it").say().used("claude-opus-5-6", 1000, 500, 0, 3000).end(protocol.ReasonDone).
		note("nice").
		start("more").used("claude-opus-5-6", 10, 20, 3000, 40).lost("claude-opus-5-6").end(protocol.ReasonInterrupted).
		read(time.Time{})
	want := Totals{
		Turns: 2, Duration: 6 * time.Second, Calls: 3, Unknown: 1,
		Tokens: protocol.Usage{InputTokens: 1010, OutputTokens: 520, CacheReadTokens: 3000, CacheWriteTokens: 3040},
		// 1010 x 4000 + 520 x 20000 + 3000 x 200 + 3040 x 5000
		Cost: 30_240_000,
	}
	if c.Totals != want {
		t.Errorf("got  %+v\nwant %+v", c.Totals, want)
	}
	if c.Title != "fix it" || c.Verdict != "" || len(c.Notes) != 1 || c.Notes[0].Text != "nice" || !slices.Equal(c.Models, []string{"claude-opus-5-6"}) {
		t.Errorf("conversation %+v", c)
	}
}

func TestRead_AModelWithNoPrice(t *testing.T) {
	c := newLog(t, "s", "/w", "claude-new").start("x").used("claude-new", 5, 6, 0, 0).end(protocol.ReasonDone).read(time.Time{})
	if c.Unpriced != 1 || c.Cost != 0 || c.Tokens.OutputTokens != 6 {
		t.Errorf("totals %+v", c.Totals)
	}
}

func TestRead_TheLastVerdictCounts(t *testing.T) {
	l := newLog(t, "s", "/w", "m").start("x").end(protocol.ReasonDone).judge(protocol.VerdictSolved)
	if v := l.read(time.Time{}).Verdict; v != protocol.VerdictSolved {
		t.Errorf("verdict %q", v)
	}
	if v := l.judge(protocol.VerdictAbandoned).read(time.Time{}).Verdict; v != protocol.VerdictAbandoned {
		t.Errorf("changed verdict %q", v)
	}
}

// The daemon can die in the middle of a call, and then nobody records it.
func TestRead_ATurnTheDaemonLeft(t *testing.T) {
	call := protocol.ToolRequested{ToolCallID: "c", Name: "bash"}
	result := protocol.ToolCompleted{ToolCallID: "c", OK: true}
	const model = "claude-opus-5-6"
	for _, c := range []struct {
		name    string
		do      func(*log) *log
		unknown int
	}{
		{"while answering", func(l *log) *log { return l.say() }, 1},
		{"before the answer", func(l *log) *log { return l }, 1},
		{"while trying again", func(l *log) *log { return l.lost(model) }, 2},
		{"while a tool ran", func(l *log) *log { return l.used(model, 1, 1, 0, 0).add(protocol.EventToolRequested, call) }, 0},
		{"after the tool", func(l *log) *log {
			return l.used(model, 1, 1, 0, 0).add(protocol.EventToolRequested, call).add(protocol.EventToolCompleted, result)
		}, 1},
		{"while the check of the project ran", func(l *log) *log {
			return l.used(model, 1, 1, 0, 0).add(protocol.EventMessageEnded, protocol.MessageEnded{})
		}, 0},
		{"after the check failed", func(l *log) *log {
			return l.used(model, 1, 1, 0, 0).add(protocol.EventMessageEnded, protocol.MessageEnded{}).add(protocol.EventDoneChecked, protocol.DoneChecked{Reminder: "r"})
		}, 1},
		{"after the model ran the check", func(l *log) *log {
			return l.used(model, 1, 1, 0, 0).add(protocol.EventToolRequested, call).add(protocol.EventToolCompleted, result).add(protocol.EventDoneChecked, protocol.DoneChecked{})
		}, 1},
	} {
		l := c.do(newLog(t, "s", "/w", model).start("x"))
		stopped := l.at.Add(-time.Second)
		if got := l.read(time.Time{}); got.Unfinished != 1 || got.Pending > 1 || got.Unknown+got.Pending != c.unknown {
			t.Errorf("%s, not opened again: %+v", c.name, got.Totals)
		}
		got := l.wait(48 * time.Hour).end(protocol.ReasonDaemonRestart).read(time.Time{})
		if got.Unknown != c.unknown || got.Unfinished != 0 || got.Duration != stopped.Sub(clock.Add(time.Second)) {
			t.Errorf("%s: %+v", c.name, got.Totals)
		}
	}
	// An answer whose use was not told is one call, not two.
	if got := newLog(t, "s", "/w", model).start("x").say().lost(model).add(protocol.EventToolRequested, call).
		add(protocol.EventMessageEnded, protocol.MessageEnded{}).read(time.Time{}); got.Unknown != 1 || got.Pending != 0 {
		t.Errorf("one call: %+v", got.Totals)
	}
	if got := newLog(t, "s", "/w", protocol.ScriptedModel).start("x").say().end(protocol.ReasonDaemonRestart).read(time.Time{}); got.Calls != 0 {
		t.Errorf("a script calls no model: %+v", got.Totals)
	}
}

func TestRead_ARecordFromBeforeUseWasKept(t *testing.T) {
	c := newLog(t, "s", "/w", "claude-opus-5-6").start("x").say().add(protocol.EventMessageEnded, protocol.MessageEnded{}).end(protocol.ReasonDone).read(time.Time{})
	if c.Calls != 1 || c.Unknown != 1 {
		t.Errorf("totals %+v", c.Totals)
	}
}

func TestSelect(t *testing.T) {
	const m = "claude-opus-5-6"
	old := newLog(t, "old", "/w", m).start("a").used(m, 1, 0, 0, 0).end(protocol.ReasonDone).note("before").judge(protocol.VerdictSolved)
	both := newLog(t, "both", "/w", m).start("b").used(m, 1, 0, 0, 0).end(protocol.ReasonDone).judge(protocol.VerdictFixed).
		wait(10*time.Hour).start("c").used(m, 2, 0, 0, 0).end(protocol.ReasonDone).note("after")
	other := newLog(t, "other", "/elsewhere", m).start("d")
	empty := newLog(t, "empty", "/w", m)
	bad := newLog(t, "bad", "/w", m).add(protocol.EventSessionNote, []int{1})
	logs := [][]protocol.Event{old.events, both.events, other.events, empty.events, bad.events}

	ids := func(all []Conversation) (ids []string) {
		for _, c := range all {
			ids = append(ids, c.ID)
		}
		return ids
	}
	var damaged []error
	tell := func(err error) { damaged = append(damaged, err) }
	if got := ids(Select(logs, "/w", time.Time{}, tell)); !slices.Equal(got, []string{"both", "old"}) || len(damaged) != 1 {
		t.Errorf("all: %v, damaged %v", got, damaged)
	}
	recent := Select(logs, "/w", clock.Add(5*time.Hour), tell)
	if got := ids(recent); !slices.Equal(got, []string{"both"}) {
		t.Fatalf("recent: %v", got)
	}
	if c := recent[0]; c.Title != "b" || c.Turns != 1 || c.Calls != 1 || c.Tokens.InputTokens != 2 || len(c.Notes) != 1 || c.Verdict != protocol.VerdictFixed {
		t.Errorf("only what is in the period: %+v", c)
	}
}

func TestRead_ADamagedEvent(t *testing.T) {
	for _, typ := range []protocol.EventType{
		protocol.EventTurnStarted, protocol.EventModelCalled, protocol.EventToolRequested, protocol.EventToolCompleted,
		protocol.EventTurnCompleted, protocol.EventSessionNote, protocol.EventSessionVerdict,
	} {
		if _, err := Read(newLog(t, "s", "/w", "m").add(typ, 3).events, time.Time{}); err == nil {
			t.Errorf("%s was read", typ)
		}
	}
}
