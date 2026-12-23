package loop

import (
	"slices"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
)

// What the person writes for themselves never reaches the model, not even when
// it is written in the middle of a turn.
func TestLoop_NotesDoNotReachTheModel(t *testing.T) {
	talk := func(note bool) [][]string {
		b := newBenchIn(t, &script{answers: [][]provider.StreamEvent{
			answer(calls("c1", "bash", in{"command": "true"}), done("one")), answer(text("Done."), done("two")), answer(text("Again."), done("three")),
		}}, Config{Mode: policy.ModeFullAccess}, askAll)
		say := func() {
			if note {
				if err := b.session.Note("this goes nowhere"); err != nil {
					t.Fatal(err)
				}
				if err := b.session.Judge(protocol.VerdictSolved); err != nil {
					t.Fatal(err)
				}
			}
		}
		b.submit("go")
		ask := b.until(protocol.EventApprovalRequired)
		say()
		id := payload[protocol.ApprovalRequest](t, ask[len(ask)-1]).ApprovalID
		if err := b.session.Resolve(id, protocol.DecisionAllow); err != nil {
			t.Fatal(err)
		}
		b.until(protocol.EventTurnCompleted)
		say()
		b.turn("go on")
		var sent [][]string
		for _, r := range b.script.requests {
			sent = append(sent, encode(t, r))
		}
		return sent
	}
	with, without := talk(true), talk(false)
	if len(with) != 3 || !slices.EqualFunc(with, without, slices.Equal[[]string]) {
		t.Errorf("the requests changed:\n%v\n%v", with, without)
	}
}
