package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

func (s *screen) shiftTab() { s.send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}) }

// inMode waits for a mode that something else put in the conversation.
func (s *screen) inMode(name, sandbox string) {
	s.t.Helper()
	s.daemon.emit("a", protocol.EventSessionModeChanged, protocol.ModeChanged{Mode: name, SandboxMode: sandbox})
	s.badge(name, sandbox)
}

func (s *screen) badge(name, sandbox string) {
	s.t.Helper()
	s.until("the mode is "+name, func() bool {
		now := s.m.(*model).talk.session
		return now.Mode == name && now.SandboxMode == sandbox
	})
	if name == "" {
		name = sandbox
	}
	s.shows(name + "   test-model")
}

func TestMode_ShiftTabGoesAround(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.inMode("assist", "workspace-write")
	for _, want := range []string{"auto", "plan", "assist"} {
		s.shiftTab()
		s.badge(want, "")
		s.shows("modo " + want + ": ")
	}
	s.wrote("a mode auto", "a mode plan", "a mode assist")
}

// Two presses in a row are two steps, though the first has not arrived.
func TestMode_PressesInARow(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.inMode("assist", "workspace-write")
	s.shiftTab()
	s.shiftTab()
	s.badge("plan", "")
	s.wrote("a mode auto", "a mode plan")
	s.settle()
	s.shows("modo plan: ")
}

func TestMode_Command(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.inMode("assist", "workspace-write")
	say := func(line string) {
		s.typed(line)
		s.key(tea.KeyEnter)
	}
	say("/mode")
	s.shows("modo assist: trabalha no projeto")
	say("/mode plan")
	s.badge("plan", "")
	s.shows("modo plan: só lê")
	say("/mode yolo")
	s.shows(`não há o modo "yolo"; há plan, assist, auto`)
	s.settle()
	s.wrote("a mode plan") // a name that does not exist does not leave
	s.inMode("", "read-only")
	say("/mode")
	s.shows("a configuração escolheu o sandbox read-only")
	if sent := s.daemon.sent(); len(sent) != 0 {
		t.Errorf("the model got %q", sent)
	}
}

func TestMode_WhileATurnRuns(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.inMode("plan", "read-only")
	startTurn(s.daemon, "a", "outra")
	s.shows("Trabalhando")
	s.shiftTab()
	s.badge("assist", "")
	s.shows("^C interrompe")
}

// The screen says a mode only when the conversation has it.
func TestMode_ThatDidNotChange(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.inMode("assist", "workspace-write")
	s.daemon.mu.Lock()
	s.daemon.feedbackErr = errors.New("the disk is full")
	s.daemon.mu.Unlock()
	s.shiftTab()
	s.shows("the disk is full")
	s.badge("assist", "workspace-write")
	s.daemon.mu.Lock()
	s.daemon.feedbackErr = nil
	s.daemon.mu.Unlock()
	s.shiftTab()
	s.badge("auto", "")
}

func TestMode_WithNoConversation(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.createErr = errors.New("no")
	s := open(t, d, nil)
	s.shows("no")
	s.shiftTab()
	s.shows("ainda não há conversa aberta")
}

func TestMode_AQuestionKeepsTheKeyboard(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.inMode("assist", "workspace-write")
	startTurn(s.daemon, "a", "roda")
	call(s.daemon, "a", "c3", "bash", `{"command":"make"}`)
	ask(s.daemon, "a", "q1", "make")
	s.shows("Esperando")
	s.shiftTab()
	s.settle()
	s.wrote()
	if !strings.Contains(s.text(), "assist   test-model") {
		t.Errorf("the mode is not on screen:\n%s", s.text())
	}
}
