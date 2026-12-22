package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLang_ChangesTheScreen(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.typed("/lang")
	s.key(tea.KeyEnter)
	s.shows("idioma da interface: pt-BR")
	s.typed("/lang EN_us.UTF-8")
	s.key(tea.KeyEnter)
	s.shows("interface language: en")
	s.shows("ask for a change")
	s.shows("2 actions in") // what was already drawn changes too
	s.typed("/lang klingon")
	s.key(tea.KeyEnter)
	s.shows(`"klingon"`)
	s.shows("en, pt-BR")
	s.shows("ask for a change")
	s.typed("/lang pt")
	s.key(tea.KeyEnter)
	s.shows("peça uma mudança")
	if sent := s.daemon.sent(); len(sent) != 0 {
		t.Errorf("the model got %q", sent)
	}
}

func TestLang_WithNoConversation(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	d.list = past
	s := open(t, d, func(o *Options) { o.Start = StartChoosing })
	s.m.(*model).choosing = false
	s.typed("/lang en")
	s.key(tea.KeyEnter)
	s.shows("interface language: en")
}

func TestParseLanguage(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"en": "en", "en_US.UTF-8": "en", "EN-gb": "en", "pt": "pt-BR", "pt-br": "pt-BR", "pt_PT": "pt-BR",
		"": "", "C": "", "de_DE": "", "entao": "",
	} {
		if got, ok := ParseLanguage(in); got != want || ok != (want != "") {
			t.Errorf("%q: %q, %v", in, got, ok)
		}
	}
}
