package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

const howDidItGo = "Como terminou esta conversa?"

// edited opens a conversation in which a file was changed.
func edited(t *testing.T) *screen {
	t.Helper()
	s := opened(t, nil)
	startTurn(s.daemon, "a", "agora conserta")
	call(s.daemon, "a", "c9", "edit", `{"path":"a.go"}`)
	result(s.daemon, "a", "c9", true, "ok")
	endTurn(s.daemon, "a", protocol.ReasonDone)
	s.until("the edit is in", func() bool { return s.m.(*model).talk.changed && !s.m.(*model).talk.running })
	return s
}

func (s *screen) wrote(want ...string) {
	s.t.Helper()
	s.until("the daemon has "+strings.Join(want, ", "), func() bool {
		s.daemon.mu.Lock()
		defer s.daemon.mu.Unlock()
		return slices.Equal(s.daemon.feedback, want)
	})
}

func TestFeedback_LeavingAsksForAVerdict(t *testing.T) {
	t.Parallel()
	for key, want := range map[string][]string{"1": {"a solved"}, "2": {"a fixed"}, "3": {"a abandoned"}, "x": nil} {
		s := edited(t)
		s.ctrl('d')
		s.shows(howDidItGo)
		s.shows("1 resolveu   2 resolveu com correção   3 abandonou")
		s.shows("outra tecla segue sem responder")
		s.settle()
		if s.quit {
			t.Fatal("it left before the answer")
		}
		s.typed(key)
		s.until("it quits", func() bool { return s.quit })
		s.wrote(want...)
	}
}

func TestFeedback_NothingToJudge(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(*screen){
		"no file changed": func(s *screen) {},
		"a change that failed": func(s *screen) {
			startTurn(s.daemon, "a", "outra")
			call(s.daemon, "a", "c9", "write", `{"path":"a.go"}`)
			result(s.daemon, "a", "c9", false, "no")
			endTurn(s.daemon, "a", protocol.ReasonDone)
		},
		"already judged": func(s *screen) {
			startTurn(s.daemon, "a", "outra")
			call(s.daemon, "a", "c9", "write", `{"path":"a.go"}`)
			result(s.daemon, "a", "c9", true, "ok")
			endTurn(s.daemon, "a", protocol.ReasonDone)
			s.daemon.emit("a", protocol.EventSessionVerdict, protocol.VerdictGiven{Verdict: protocol.VerdictSolved})
		},
		"a turn still runs": func(s *screen) {
			startTurn(s.daemon, "a", "outra")
			call(s.daemon, "a", "c9", "write", `{"path":"a.go"}`)
			result(s.daemon, "a", "c9", true, "ok")
		},
	} {
		s := opened(t, nil)
		prepare(s)
		s.settle()
		s.ctrl('d')
		s.lacks(howDidItGo)
		s.until(name+": it quits", func() bool { return s.quit })
	}
}

func TestFeedback_AsksBeforeAnotherConversation(t *testing.T) {
	t.Parallel()
	s := edited(t)
	conversation(s.daemon, "b")
	s.ctrl('r')
	s.shows("Continuar uma conversa")
	s.key(tea.KeyDown)
	s.key(tea.KeyEnter)
	s.shows(howDidItGo)
	s.typed("2")
	s.until("the other opens", func() bool { return s.m.(*model).talk.session.ID == "b" })
	s.wrote("a fixed")
	s.lacks(howDidItGo)
}

func TestFeedback_TwiceCtrlCAsksToo(t *testing.T) {
	t.Parallel()
	s := edited(t)
	s.ctrl('c')
	s.ctrl('c')
	s.shows(howDidItGo)
	s.ctrl('c')
	s.until("it quits", func() bool { return s.quit })
	s.wrote()
}

func TestFeedback_AVerdictThatWasNotRecorded(t *testing.T) {
	t.Parallel()
	s := edited(t)
	s.daemon.feedbackErr = errors.New("disk is full")
	s.ctrl('d')
	s.typed("1")
	s.shows("disk is full")
	if s.quit {
		t.Fatal("it left as if the verdict was recorded")
	}
	s.ctrl('d')
	s.shows(howDidItGo)
	s.typed("x")
	s.until("it quits", func() bool { return s.quit })
}

func TestFeedback_VerdictAtAnyTime(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/verdict")
	s.key(tea.KeyEnter)
	s.shows(howDidItGo)
	s.send(tea.PasteMsg{Content: "colado"})
	s.typed("1")
	s.shows("veredito gravado: resolveu")
	s.wrote("a solved")
	s.daemon.emit("a", protocol.EventSessionVerdict, protocol.VerdictGiven{Verdict: protocol.VerdictSolved})
	s.settle()
	s.typed("/verdict")
	s.lacks("veredito gravado")
	s.key(tea.KeyEnter)
	s.shows("agora: resolveu")
	s.key(tea.KeyEscape)
	s.lacks(howDidItGo)
	s.wrote("a solved")
	if len(s.daemon.sent()) != 0 {
		t.Errorf("the model got %q", s.daemon.sent())
	}
}

func TestFeedback_Note(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	startTurn(s.daemon, "a", "outra")
	s.shows("Trabalhando")
	s.typed("/note  foi pelo caminho errado ")
	s.key(tea.KeyEnter)
	s.shows("nota gravada")
	s.wrote("a note foi pelo caminho errado")
	s.typed("/note")
	s.key(tea.KeyEnter)
	s.shows("escreva a nota depois de /note")
	s.typed("/notebook")
	s.key(tea.KeyEnter)
	s.shows("❯ /notebook") // not ours: it waits in the queue as any message
	s.wrote("a note foi pelo caminho errado")

	s.daemon.mu.Lock()
	s.daemon.feedbackErr = errors.New("disk is full")
	s.daemon.mu.Unlock()
	s.typed("/note importante")
	s.key(tea.KeyEnter)
	s.shows("disk is full")
	s.shows("│ ❯ /note importante")
}

func TestFeedback_BeforeThereIsAConversation(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.createErr = errors.New("no such directory")
	s := open(t, d, nil)
	s.shows("no such directory")
	for _, command := range []string{"/note x", "/verdict"} {
		s.typed(command)
		s.key(tea.KeyEnter)
		s.shows("ainda não há conversa")
		s.shows("│ ❯ " + command)
		s.m.(*model).input.Reset()
	}
}
