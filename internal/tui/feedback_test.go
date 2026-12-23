package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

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
	for key, want := range map[string][]string{"1": {"a solved"}, "2": {"a fixed"}, "3": {"a abandoned"}} {
		s := edited(t)
		s.ctrl('d')
		s.shows(howDidItGo)
		s.shows("1 resolveu   2 resolveu com correção   3 abandonou")
		s.shows("1, 2 ou 3 responde   Esc segue sem responder")
		s.settle()
		if s.quit {
			t.Fatal("it left before the answer")
		}
		s.typed(key)
		s.until("it quits", func() bool { return s.quit })
		s.wrote(want...)
	}
}

func TestFeedback_LeavingWithoutAVerdict(t *testing.T) {
	t.Parallel()
	for name, press := range map[string]func(*screen){
		"esc":    func(s *screen) { s.key(tea.KeyEscape) },
		"ctrl+c": func(s *screen) { s.ctrl('c') },
		"ctrl+d": func(s *screen) { s.ctrl('d') },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := edited(t)
			s.ctrl('d')
			s.shows(howDidItGo)
			press(s)
			s.until("it quits", func() bool { return s.quit })
			s.wrote()
		})
	}
}

// A key that is not an answer used to close the question, and the person left
// thinking that the verdict was recorded.
func TestFeedback_AKeyThatIsNotAnAnswerKeepsTheQuestion(t *testing.T) {
	t.Parallel()
	for name, ask := range map[string]func(*screen){
		"leaving":  func(s *screen) { s.ctrl('d') },
		"/verdict": func(s *screen) { s.typed("/verdict"); s.key(tea.KeyEnter) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := edited(t)
			ask(s)
			s.shows(howDidItGo)
			s.key(tea.KeyEnter)
			s.typed("resolveu 4")
			s.settle()
			s.shows(howDidItGo)
			if s.quit {
				t.Fatal("it left without an answer")
			}
			s.typed("1")
			s.wrote("a solved")
			s.shows("peça uma mudança") // nothing that was typed went to the line
		})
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
	s.key(tea.KeyEscape)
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
	s.shows("não há o comando /notebook") // it is not a note
	s.wrote("a note foi pelo caminho errado")
	s.m.(*model).input.Reset()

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

// A key meant for a question about a command must never answer another one.
func TestFeedback_ATurnClosesTheQuestion(t *testing.T) {
	t.Parallel()
	s := edited(t)
	s.typed("/verdict")
	s.key(tea.KeyEnter)
	s.shows(howDidItGo)
	startTurn(s.daemon, "a", "de outra tela")
	s.until("the turn runs", func() bool { return s.m.(*model).talk.running })
	s.lacks(howDidItGo)

	s = edited(t)
	s.typed("mais uma")
	s.key(tea.KeyEnter)
	if !s.m.(*model).sending {
		t.Fatal("the turn is not on its way")
	}
	s.ctrl('d')
	s.lacks(howDidItGo)
	s.until("it quits", func() bool { return s.quit })
}

func TestFeedback_ANoteNeverMixesWithAMessage(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	startTurn(s.daemon, "a", "outra")
	s.shows("Trabalhando")
	s.typed("conserta X")
	s.key(tea.KeyEnter)
	s.typed("/note se perdeu")
	endTurn(s.daemon, "a", protocol.ReasonInterrupted)
	s.shows("volta quando a linha esvaziar")
	s.shows("│ ❯ /note se perdeu")
	s.key(tea.KeyEnter)
	s.wrote("a note se perdeu")
	s.shows("│ ❯ conserta X")
	if sent := s.daemon.sent(); len(sent) != 0 {
		t.Errorf("the model got %q", sent)
	}

	// A note that failed does not swallow what was typed meanwhile.
	s = opened(t, nil)
	s.daemon.feedbackErr = errors.New("disk is full")
	s.typed("/note perdida")
	_, failed := s.m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	s.typed("conserta Y")
	s.send(failed())
	s.shows("disk is full")
	s.key(tea.KeyEnter)
	s.until("only the message goes", func() bool { return slices.Equal(s.daemon.sent(), []string{"conserta Y"}) })
	s.shows("│ ❯ /note perdida")
}

func TestFeedback_ALateAnswer(t *testing.T) {
	t.Parallel()
	s := edited(t)
	conversation(s.daemon, "b")
	s.daemon.feedbackErr = errors.New("disk is full")
	s.typed("/note perdida")
	_, note := s.m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	s.daemon.feedbackErr = nil
	s.ctrl('d')
	s.shows(howDidItGo)
	_, verdict := s.m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
	s.run(s.m.(*model).open("b", false))
	s.until("the other opens", func() bool { return s.m.(*model).talk.session.ID == "b" })
	s.send(verdict())
	s.settle()
	if s.quit {
		t.Error("it quit from a conversation opened later")
	}
	s.daemon.feedbackErr = errors.New("disk is full")
	s.send(note())
	s.shows("│ ❯ /note perdida")
}

func TestFeedback_VerdictWithAWordIsStillOurs(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/verdict solved")
	s.key(tea.KeyEnter)
	s.shows(howDidItGo)
	if sent := s.daemon.sent(); len(sent) != 0 {
		t.Errorf("the model got %q", sent)
	}
}

func TestFeedback_WhatWasRecordedHidesNothing(t *testing.T) {
	t.Parallel()
	now := clock
	s := opened(t, func(o *Options) { o.Now = func() time.Time { return now } })
	startTurn(s.daemon, "a", "outra")
	s.shows("Trabalhando")
	s.typed("/note x")
	s.key(tea.KeyEnter)
	s.shows("nota gravada")
	now = now.Add(5 * time.Second)
	s.shows("Trabalhando")
	now = now.Add(-5 * time.Second)
	s.shows("nota gravada")
	s.daemon.link(errors.New("gone"))
	s.shows("Sem conexão")
}

// A command that does not exist used to go to the model, which cost money.
func TestCommand_ThatDoesNotExist(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"/veredict", "/veredito", "/nota se perdeu", "/Verdict"} {
		s := opened(t, nil)
		s.typed(line)
		s.key(tea.KeyEnter)
		name, _ := split(line)
		s.shows("não há o comando " + name + "; há /lang, /mode, /note, /verdict")
		s.shows("│ ❯ " + line) // so that it can be corrected
		s.settle()
		if sent := s.daemon.sent(); len(sent) != 0 {
			t.Errorf("the model got %q", sent)
		}
	}
}

func TestCommand_APathIsForTheModel(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"/usr/bin/go não abre", "/ sozinha", "/etc/hosts", "/2 do total"} {
		s := opened(t, nil)
		s.typed(line)
		s.key(tea.KeyEnter)
		s.until("the message goes", func() bool { return slices.Equal(s.daemon.sent(), []string{line}) })
	}
}
