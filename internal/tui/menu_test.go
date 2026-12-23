package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

const (
	aboutLang    = "Mostra ou troca o idioma da interface"
	aboutNote    = "Grava o que você escrever depois"
	aboutVerdict = "Diz como a conversa terminou"
)

func TestMenu_ShowsWhatMatches(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.lacks(aboutNote)
	s.typed("/")
	s.shows("❯ /lang")
	s.shows(aboutNote)
	s.shows(aboutVerdict)
	s.shows("Tab completa")
	s.typed("ve")
	s.shows("❯ /verdict")
	s.lacks(aboutNote)
	s.typed("redict")
	s.lacks(aboutVerdict)
}

func TestMenu_OnlyForTheNameOfACommand(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"/note x", "/usr/bin", "veja /note", " /note"} {
		s := opened(t, nil)
		s.typed(line)
		s.settle()
		s.lacks(aboutNote)
	}
}

func TestMenu_Tab(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/ver")
	s.key(tea.KeyTab)
	s.shows("│ ❯ /verdict")
	s.lacks(howDidItGo) // it completes, and only Enter runs it
	s.key(tea.KeyEnter)
	s.shows(howDidItGo)
	s.typed("1")
	s.wrote("a solved")

	s = opened(t, nil)
	s.typed("/")
	s.key(tea.KeyDown)
	s.key(tea.KeyDown)
	s.key(tea.KeyTab)
	s.typed("o caminho certo")
	s.key(tea.KeyEnter)
	s.wrote("a note o caminho certo")
}

func TestMenu_Enter(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/ver")
	s.key(tea.KeyEnter)
	s.shows(howDidItGo)
	s.key(tea.KeyEscape)

	s.typed("/no")
	s.key(tea.KeyEnter)
	s.shows("│ ❯ /note") // a note needs its text
	s.lacks("escreva a nota")
	s.typed("faltou teste")
	s.key(tea.KeyEnter)
	s.wrote("a note faltou teste")
	if sent := s.daemon.sent(); len(sent) != 0 {
		t.Errorf("the model got %q", sent)
	}
}

func TestMenu_Arrows(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/")
	s.key(tea.KeyUp)
	s.shows("❯ /lang") // it stops at the ends
	for range 5 {
		s.key(tea.KeyDown)
	}
	s.shows("❯ /verdict")
	s.key(tea.KeyUp)
	s.shows("❯ /note")
	s.typed("l")
	s.shows("❯ /lang") // typing goes back to the first
}

func TestMenu_Esc(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/no")
	s.key(tea.KeyEscape)
	s.lacks(aboutNote)
	s.shows("│ ❯ /no")
	s.typed("t")
	s.shows(aboutNote)
}

// A question about a command keeps the keyboard: the menu must not take it.
func TestMenu_GivesWayToAQuestion(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/no")
	s.shows(aboutNote)
	startTurn(s.daemon, "a", "roda os testes")
	call(s.daemon, "a", "c3", "bash", `{"command":"go test ./..."}`)
	ask(s.daemon, "a", "q1", "go test ./...")
	s.shows("Esperando")
	s.lacks(aboutNote)
}
