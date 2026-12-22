package tui

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

// watch is a clock that a test moves.
type watch struct{ passed atomic.Int64 }

func (w *watch) now() time.Time       { return clock.Add(time.Duration(w.passed.Load())) }
func (w *watch) wait(d time.Duration) { w.passed.Add(int64(d)) }
func (w *watch) options(o *Options)   { o.Now = w.now }

func ask(d *fakeDaemon, id, approval, command string) {
	d.emit(id, protocol.EventApprovalRequired, protocol.ApprovalRequest{ApprovalID: approval, Command: command, ExpiresAt: clock.Add(time.Minute)})
}

// asked returns a screen with a question on it.
func asked(t *testing.T, command string) (*screen, *watch) {
	t.Helper()
	d, w := newFakeDaemon(), &watch{}
	s := open(t, d, w.options)
	s.shows("test-model")
	startTurn(d, "new", "roda os testes")
	call(d, "new", "c1", "bash", `{"command":"make check"}`)
	s.shows("Rodando make check")
	ask(d, "new", "q1", command)
	s.shows("a permite   d nega")
	return s, w
}

func TestApproval_Keys(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		press func(*screen)
		want  []string
	}{
		"a allows":         {func(s *screen) { s.typed("a") }, []string{"new q1 allow"}},
		"d denies":         {func(s *screen) { s.typed("d") }, []string{"new q1 deny"}},
		"enter denies":     {func(s *screen) { s.key(tea.KeyEnter) }, []string{"new q1 deny"}},
		"esc denies":       {func(s *screen) { s.key(tea.KeyEscape) }, []string{"new q1 deny"}},
		"others do not":    {func(s *screen) { s.typed("A"); s.typed("y?s"); s.ctrl('r'); s.key(tea.KeyTab) }, nil},
		"a paste does not": {func(s *screen) { s.send(tea.PasteMsg{Content: "a"}) }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, w := asked(t, "make check")
			s.shows("a permite   d nega")
			s.shows("Esperando sua resposta")
			w.wait(time.Second)
			c.press(s)
			s.settle()
			if got := s.daemon.answered(); !slices.Equal(got, c.want) {
				t.Errorf("answered %q, want %q", got, c.want)
			}
			if in := s.m.(*model).input.Value(); in != "" {
				t.Errorf("%q reached the input", in)
			}
			if s.m.View().Cursor != nil {
				t.Error("the cursor says that the input has the keyboard")
			}
		})
	}
}

// A question can come in the middle of a word.
func TestApproval_AKeyBeingTypedIsNotAnAnswer(t *testing.T) {
	t.Parallel()
	s, w := asked(t, "make check")
	for range 5 {
		s.typed("a")
		w.wait(200 * time.Millisecond)
	}
	s.key(tea.KeyEnter)
	s.settle()
	if got := s.daemon.answered(); len(got) != 0 {
		t.Fatalf("typing answered %q", got)
	}
	w.wait(calm)
	s.typed("a")
	w.wait(calm)
	s.typed("a") // the answer is on its way
	s.settle()
	if got := s.daemon.answered(); len(got) != 1 {
		t.Errorf("answered %q", got)
	}
}

func TestApproval_TheAnswerStays(t *testing.T) {
	t.Parallel()
	for decision, says := range map[protocol.ApprovalDecision]string{protocol.DecisionAllow: "você permitiu", protocol.DecisionDeny: "negado"} {
		s, _ := asked(t, "make check")
		s.daemon.emit("new", protocol.EventApprovalResolved, protocol.ApprovalResolved{ApprovalID: "q1", Decision: decision})
		s.shows(says)
		s.lacks("Rodar este comando?")
		s.lacks("ninguém respondeu")
		s.typed("ok") // the keyboard is back
		s.shows("❯ ok")
		s.key(tea.KeyTab)
		s.shows("Rodar este comando?")
		s.shows(says)
	}
}

func TestApproval_NobodyAnswered(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	startTurn(d, "new", "x")
	d.emit("new", protocol.EventApprovalRequired, protocol.ApprovalRequest{ApprovalID: "q1", Command: "make", ExpiresAt: clock})
	d.emit("new", protocol.EventApprovalResolved, protocol.ApprovalResolved{ApprovalID: "q1", Decision: protocol.DecisionDeny})
	s.shows("ninguém respondeu a tempo")
}

func TestApproval_InterruptAndEndGiveTheKeyboardBack(t *testing.T) {
	t.Parallel()
	s, _ := asked(t, "make check")
	s.ctrl('c')
	s.until("the interruption is sent", func() bool {
		s.daemon.mu.Lock()
		defer s.daemon.mu.Unlock()
		return s.daemon.interrupted == 1
	})
	endTurn(s.daemon, "new", protocol.ReasonDaemonRestart) // with no answer in the log
	s.shows("o daemon parou")
	s.lacks("Rodar este comando?")
	s.typed("oi")
	s.shows("❯ oi")
}

func TestApproval_AnAnswerThatDidNotArriveCanBeGivenAgain(t *testing.T) {
	t.Parallel()
	s, w := asked(t, "make check")
	s.daemon.mu.Lock()
	s.daemon.answerErr = errors.New("reach the daemon: gone")
	s.daemon.mu.Unlock()
	for range 2 {
		w.wait(time.Second)
		s.typed("a")
		s.shows("reach the daemon")
	}
	if got := s.daemon.answered(); len(got) != 2 {
		t.Errorf("answered %q", got)
	}
}

// What the person approves is what runs, so nothing in it is hidden.
func TestApproval_ShowsTheWholeCommand(t *testing.T) {
	t.Parallel()
	s, _ := asked(t, "echo ok\x1b[2K\rrm -rf x \u202e\u200b\n"+strings.Repeat("palavra ", 30)+"fim-do-comando")
	for _, want := range []string{`echo ok\x1b[2K\rrm -rf x \u202e\u200b`, "fim-do-comando"} {
		s.shows(want)
	}
	if got := exposed("é\x01\u202e", true); got != `\u00e9\x01\u202e` {
		t.Errorf("without Unicode: %q", got)
	}
}

func TestApproval_SaysWhenTheCommandDoesNotFit(t *testing.T) {
	t.Parallel()
	s, _ := asked(t, "make check")
	s.lacks("↑ mais")
	s, _ = asked(t, strings.Repeat("echo\n", 40)+"true")
	s.shows("a permite   d nega   ↑ mais ")
}

func TestApproval_ComesIntoView(t *testing.T) {
	t.Parallel()
	d, w := newFakeDaemon(), &watch{}
	s := open(t, d, w.options)
	s.shows("test-model")
	startTurn(d, "new", "x")
	d.emit("new", protocol.EventMessageDelta, protocol.MessageDelta{Text: strings.Repeat("linha\n\n", 60)})
	s.shows("linha")
	s.key(tea.KeyHome)
	s.shows("linhas abaixo")
	ask(d, "new", "q1", "make")
	s.shows("Rodar este comando?")
	s.key(tea.KeyPgUp)
	s.lacks("Rodar este comando?")
	s.key(tea.KeyEnd)
	s.key(tea.KeyUp)
	s.key(tea.KeyDown)
	s.shows("Rodar este comando?")
}

func TestEndings(t *testing.T) {
	t.Parallel()
	for reason, says := range map[string]string{
		protocol.ReasonMaxIterations: "limite de rodadas", protocol.ReasonRepeatLoop: "repetia a mesma ação", protocol.ReasonMaxTokens: "foi cortada",
	} {
		d := newFakeDaemon()
		s := open(t, d, nil)
		s.shows("test-model")
		startTurn(d, "new", "x")
		endTurn(d, "new", reason)
		s.shows(says)
	}
}
