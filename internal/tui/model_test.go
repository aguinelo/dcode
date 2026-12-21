package tui

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

func TestScreen_NewSessionWelcomesAndSendsATurn(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("dcode 1.2.3")
	s.shows("test-model")
	s.shows("O que vamos mudar em /work/projects/dcode?")

	s.typed("arruma isso")
	s.shows("│ ❯ arruma isso")
	s.key(tea.KeyEnter)
	s.until("the turn is sent", func() bool { return len(d.sent()) == 1 })
	if got := d.sent()[0]; got != "arruma isso" {
		t.Errorf("sent %q", got)
	}
	startTurn(d, "new", "arruma isso")
	s.shows("Trabalhando")
	s.shows("^C interrompe")
	s.lacks("O que vamos mudar")
	d.emit("new", protocol.EventMessageDelta, protocol.MessageDelta{Text: "Feito"})
	s.shows("Feito")
	endTurn(d, "new", protocol.ReasonDone)
	s.until("the turn ends", func() bool { return !strings.Contains(s.text(), "^C interrompe") })
	s.shows("Feito")
	s.lacks("O que vamos mudar")
}

func TestScreen_NewlineKeysDoNotSend(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	s.typed("a")
	s.send(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	s.typed("b")
	s.send(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	s.typed("c")
	s.ctrl('j')
	s.send(tea.PasteMsg{Content: "d\ne"})
	if len(d.sent()) != 0 {
		t.Fatalf("sent %q too early", d.sent())
	}
	s.key(tea.KeyEnter)
	s.until("the turn is sent", func() bool { return len(d.sent()) == 1 })
	if got := d.sent()[0]; got != "a\nb\nc\nd\ne" {
		t.Errorf("sent %q", got)
	}
}

func TestScreen_ALongPasteIsSentWhole(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	long := strings.TrimSuffix(strings.Repeat("one line of a log\n", 60), "\n")
	s.send(tea.PasteMsg{Content: long})
	s.key(tea.KeyEnter)
	s.until("the turn is sent", func() bool { return len(d.sent()) == 1 })
	if got := d.sent()[0]; got != long {
		t.Errorf("sent %d bytes of %d", len(got), len(long))
	}
}

func TestScreen_BlankInputSendsNothing(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	s.typed("  ")
	s.key(tea.KeyEnter)
	s.settle()
	if len(d.sent()) != 0 {
		t.Errorf("sent %q", d.sent())
	}
}

func TestScreen_MessagesTypedDuringATurnBecomeOneTurn(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	startTurn(d, "new", "x")
	s.shows("Trabalhando")
	for _, text := range []string{"um", "dois", "três"} {
		s.typed(text)
		s.key(tea.KeyEnter)
	}
	s.shows("na fila")
	s.shows("dois")
	s.settle()
	if len(d.sent()) != 0 {
		t.Fatalf("sent %q during the turn", d.sent())
	}
	endTurn(d, "new", protocol.ReasonDone)
	s.until("the queue is sent", func() bool { return len(d.sent()) == 1 })
	s.settle()
	if got := d.sent(); !reflect.DeepEqual(got, []string{"um\n\ndois\n\ntrês"}) {
		t.Errorf("sent %q, want one turn in the order typed", got)
	}
	s.lacks("na fila")
}

func TestScreen_EscBringsTheQueueBack(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	s.shows("Trabalhando")
	s.typed("espera")
	s.key(tea.KeyEnter)
	s.shows("na fila")
	s.key(tea.KeyEscape)
	s.lacks("na fila")
	s.shows("│ ❯ espera")
}

func TestScreen_CtrlC(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	s.shows("Trabalhando")
	s.typed("depois")
	s.key(tea.KeyEnter)
	s.ctrl('c')
	s.until("the turn is interrupted", func() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.interrupted == 1 })
	s.shows("interrompendo")
	endTurn(d, "new", protocol.ReasonInterrupted)
	s.shows("turno interrompido")
	s.settle()
	if len(d.sent()) != 0 {
		t.Errorf("an interrupted turn started another: %q", d.sent())
	}
	s.shows("│ ❯ depois") // the queue is not lost, and not sent

	s.ctrl('c')
	s.lacks("depois")
	if s.quit {
		t.Fatal("^C with text quit")
	}
	s.ctrl('c')
	s.shows("^C de novo para sair")
	s.typed("a") // any other key takes the warning back
	s.lacks("de novo para sair")
	s.key(tea.KeyBackspace)
	s.ctrl('c')
	s.ctrl('c')
	s.until("it quits", func() bool { return s.quit })
}

func TestScreen_CtrlDQuits(t *testing.T) {
	t.Parallel()
	s := open(t, newFakeDaemon(), nil)
	s.ctrl('d')
	s.until("it quits", func() bool { return s.quit })
}

func TestScreen_ARefusedTurnGoesBackToTheLine(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.submitErr = errors.New("disk is full")
	s := open(t, d, nil)
	s.shows("test-model")
	s.typed("importante")
	s.key(tea.KeyEnter)
	s.shows("disk is full")
	s.shows("│ ❯ importante")
}

func TestScreen_ReopenedConversationLooksTheSame(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	live := open(t, d, nil)
	live.shows("test-model")
	conversation(d, "new")
	// The fake log now holds the session twice; the second half is the turn.
	live.shows("O teste falhou.")

	again := newFakeDaemon()
	again.logs = d.logs
	again.list = []protocol.Conversation{{ID: "new", Title: "conserta o teste", Turns: 1, LastActivity: clock}}
	back := open(t, again, func(o *Options) { o.Start = StartLast })
	back.shows("O teste falhou.")
	live.settle()
	back.settle()
	if live.raw() != back.raw() {
		t.Errorf("live:\n%s\nreopened:\n%s", live.text(), back.text())
	}
	if again.created != 0 {
		t.Error("continuing created a session")
	}
	back.lacks("O que vamos mudar")
}

func TestScreen_ContinueWithNothingToContinue(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.list = past[2:] // nothing was ever asked in it
	s := open(t, d, func(o *Options) { o.Start = StartLast })
	s.shows("Nenhuma conversa para continuar")
	s.shows("dcode 1.2.3")
	if d.created != 1 {
		t.Errorf("created %d sessions, want 1", d.created)
	}
}

func TestScreen_ChoosingAConversation(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.list = past
	conversation(d, "a")
	d.open("b")
	startTurn(d, "b", "por que duplica")
	s := open(t, d, func(o *Options) { o.Start = StartChoosing })
	s.shows("❯ conserta o teste")
	s.shows("20 min")
	s.shows("1 turno")
	s.shows("ontem")
	s.shows("4 turnos")
	if d.created != 0 {
		t.Fatal("choosing created a session")
	}
	s.key(tea.KeyUp) // the list does not wrap around
	s.shows("❯ conserta o teste")
	s.key(tea.KeyDown)
	s.shows("❯ por que o log")
	s.key(tea.KeyDown)
	s.shows("❯ por que o log")
	s.key(tea.KeyEnter)
	s.shows("❯ por que duplica")
	s.lacks("Continuar uma conversa")

	s.ctrl('r')
	s.typed("CONS")
	s.shows("filtrar CONS")
	s.lacks("por que o log")
	s.lacks("aberta") // the open one is filtered out
	s.typed("zz")
	s.shows("Nada com esse filtro.")
	s.key(tea.KeyEnter) // chooses nothing
	s.shows("Nada com esse filtro.")
	for range 2 {
		s.key(tea.KeyBackspace)
	}
	s.shows("❯ conserta o teste")
	s.key(tea.KeyEscape) // first the filter
	s.shows("❯")
	s.lacks("CONS")
	s.key(tea.KeyUp)
	s.key(tea.KeyEnter)
	s.shows("O teste falhou.")
	s.lacks("❯ por que duplica")
}

func TestScreen_EscWhileChoosingStartsANewConversation(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.list = past
	s := open(t, d, func(o *Options) { o.Start = StartChoosing })
	s.shows("❯ conserta o teste")
	s.key(tea.KeyEscape)
	s.shows("dcode 1.2.3")
	if d.created != 1 {
		t.Errorf("created %d sessions, want 1", d.created)
	}
}

func TestScreen_ChoosingWithAnEmptyListStartsANewConversation(t *testing.T) {
	t.Parallel()
	s := open(t, newFakeDaemon(), func(o *Options) { o.Start = StartChoosing })
	s.shows("dcode 1.2.3")
	s.ctrl('r') // an empty list does not take the keyboard
	s.settle()
	s.typed("oi")
	s.shows("│ ❯ oi")
}

func TestScreen_ALateEventOfTheOldSessionIsDropped(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.list = past
	conversation(d, "a")
	s := open(t, d, nil)
	s.shows("dcode 1.2.3")
	old := s.m.(*model).follow
	s.ctrl('r')
	s.shows("❯ conserta o teste")
	s.key(tea.KeyEnter)
	s.shows("O teste falhou.")
	s.send(streamMsg{follow: old, items: []streamItem{{event: protocol.Event{Type: protocol.EventTurnStarted, Payload: []byte(`{"text":"fantasma"}`)}}}})
	s.lacks("fantasma")
	s.send(streamMsg{follow: old, items: []streamItem{{ended: errors.New("old stream ended")}}})
	s.lacks("old stream ended")
}

func TestScreen_SaysWhenTheDaemonIsUnreachable(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	d.link(errors.New("connection refused"))
	s.shows("Sem conexão com o daemon")
	d.link(nil)
	s.until("it recovers", func() bool { return !strings.Contains(s.text(), "Sem conexão") })
}

func TestScreen_FailuresToOpenAreVisible(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.createErr = errors.New("invalid workspace: gone")
	open(t, d, nil).shows("invalid workspace: gone")

	d = newFakeDaemon()
	d.listErr = errors.New("cannot list")
	open(t, d, func(o *Options) { o.Start = StartLast }).shows("cannot list")

	d = newFakeDaemon()
	d.list = past // but the daemon does not have session a
	open(t, d, func(o *Options) { o.Start = StartLast }).shows("session not found")
}

func TestScreen_AnEmbeddedDaemonThatDiesEndsTheProgram(t *testing.T) {
	t.Parallel()
	gone := make(chan error, 1)
	s := open(t, newFakeDaemon(), func(o *Options) { o.Gone = gone })
	gone <- errors.New("socket vanished")
	s.until("it quits", func() bool { return s.quit })
	if err := s.m.(*model).fatal; err == nil || !strings.Contains(err.Error(), "socket vanished") {
		t.Errorf("reason = %v", err)
	}
}

func TestScreen_IdleDoesNotTick(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	time.Sleep(200 * time.Millisecond)
	s.settle()
	if s.ticks != 0 {
		t.Fatalf("%d ticks while idle", s.ticks)
	}
	startTurn(d, "new", "x")
	s.until("it animates", func() bool { return s.ticks >= 2 })
	endTurn(d, "new", protocol.ReasonDone)
	s.until("the turn ends", func() bool { return !s.m.(*model).talk.running })
	time.Sleep(200 * time.Millisecond)
	s.settle()
	before := s.ticks
	time.Sleep(200 * time.Millisecond)
	s.settle()
	if s.ticks != before {
		t.Error("it kept ticking after the turn")
	}
}

func TestScreen_ScrollingStopsFollowing(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.open("a")
	startTurn(d, "a", "conta")
	var long strings.Builder
	for i := range 100 {
		long.WriteString("linha " + strings.Repeat("i", i%7) + string(rune('A'+i%26)) + "\n")
	}
	d.emit("a", protocol.EventMessageDelta, protocol.MessageDelta{Text: long.String() + "fim do texto"})
	d.list = past
	s := open(t, d, func(o *Options) { o.Start = StartLast })
	s.shows("fim do texto")
	s.lacks("linhas abaixo")

	s.key(tea.KeyPgUp)
	s.shows("linhas abaixo   End volta ao fim")
	s.lacks("fim do texto")
	top := s.lines()[1]
	d.emit("a", protocol.EventMessageDelta, protocol.MessageDelta{Text: "\nmais uma\nmais duas"})
	s.settle()
	if got := s.lines()[1]; got != top {
		t.Errorf("new output moved the screen: %q became %q", top, got)
	}
	s.key(tea.KeyEnd)
	s.shows("mais duas")
	s.key(tea.KeyHome)
	s.shows("❯ conta")
	s.key(tea.KeyDown) // with nothing typed, arrows scroll
	s.lacks("❯ conta")
	s.key(tea.KeyUp)
	s.shows("❯ conta")
	s.key(tea.KeyPgDown)
	s.lacks("❯ conta")
}

func TestScreen_HelpOnlyOnAnEmptyLine(t *testing.T) {
	t.Parallel()
	s := open(t, newFakeDaemon(), nil)
	s.shows("test-model")
	s.typed("a?")
	s.shows("│ ❯ a?")
	s.lacks("Quebra a linha sem enviar")
	s.ctrl('c')
	s.typed("?")
	s.shows("Quebra a linha sem enviar")
	s.typed("x")
	s.lacks("Quebra a linha sem enviar")
	s.lacks("❯ x")
}

func TestScreen_ARefusedStreamDoesNotSwallowTheNextMessage(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	m := s.m.(*model)
	first := m.follow
	s.send(streamMsg{follow: first, items: []streamItem{{ended: errors.New("session is gone")}}})
	s.shows("session is gone")
	s.typed("ainda aqui")
	s.key(tea.KeyEnter)
	s.until("the message is sent", func() bool { return len(d.sent()) == 1 })
	if m.follow == nil || m.follow == first {
		t.Error("the message went to a session the screen does not follow")
	}
}
