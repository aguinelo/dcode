package tui

import (
	"testing"

	"github.com/aguinelo/dcode/internal/protocol"
)

const verify = "make check"

func changed(t *testing.T) (*fakeDaemon, *screen) {
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	call(d, "new", "c1", "edit", `{"path":"a.go"}`)
	result(d, "new", "c1", true, "ok")
	d.emit("new", protocol.EventMessageDelta, protocol.MessageDelta{Text: "Mudei o arquivo."})
	return d, s
}

func verified(d *fakeDaemon, id string, answer protocol.ApprovalDecision) {
	d.emit("new", protocol.EventApprovalRequired, protocol.ApprovalRequest{ApprovalID: id, Tool: "bash", Command: verify, ExpiresAt: clock.Add(1e11)})
	d.emit("new", protocol.EventApprovalResolved, protocol.ApprovalResolved{ApprovalID: id, Decision: answer})
}

func TestCheck_ASummaryHasTheSeal(t *testing.T) {
	t.Parallel()
	d, s := changed(t)
	d.emit("new", protocol.EventApprovalRequired, protocol.ApprovalRequest{ApprovalID: "q", Tool: "bash", Command: verify, ExpiresAt: clock.Add(1e11)})
	s.shows("Rodar este comando?")
	d.emit("new", protocol.EventApprovalResolved, protocol.ApprovalResolved{ApprovalID: "q", Decision: protocol.DecisionAllow})
	s.shows("Conferindo make check")
	d.emit("new", protocol.EventDoneChecked, protocol.DoneChecked{Met: []string{verify}})
	s.shows("Conferir  make check")
	endTurn(d, "new", protocol.ReasonDone)
	s.shows("2 ações em 0,0 s, verificado")
}

func TestCheck_ATurnThatFailedShowsWhy(t *testing.T) {
	t.Parallel()
	d, s := changed(t)
	verified(d, "q", protocol.DecisionAllow)
	d.emit("new", protocol.EventDoneChecked, protocol.DoneChecked{Unmet: []string{verify}, Output: "FAIL: TestSoma"})
	endTurn(d, "new", protocol.ReasonIncomplete)
	s.shows("FAIL: TestSoma")
	s.shows("a verificação do projeto ainda falha")
	s.lacks("verificado")
}

func TestCheck_NothingCheckedIsSaid(t *testing.T) {
	t.Parallel()
	d, s := changed(t)
	d.emit("new", protocol.EventDoneChecked, protocol.DoneChecked{Reminder: "r"})
	d.emit("new", protocol.EventMessageDelta, protocol.MessageDelta{Text: "Nada foi testado."})
	endTurn(d, "new", protocol.ReasonUnverified)
	s.shows("DCODE_VERIFY_COMMAND")
	s.shows("Mudei o arquivo.\n")
	s.shows("Nada foi testado.")
	s.lacks(", verificado")

	d, s = changed(t)
	verified(d, "q", protocol.DecisionDeny)
	d.emit("new", protocol.EventDoneChecked, protocol.DoneChecked{Unavailable: []string{verify}, Reminder: "r"})
	d.emit("new", protocol.EventMessageDelta, protocol.MessageDelta{Text: "Nada foi testado."})
	endTurn(d, "new", protocol.ReasonUnverified)
	s.shows("a verificação do projeto não rodou")
	s.shows("Mudei o arquivo.")
	s.lacks("DCODE_VERIFY_COMMAND")
}
