package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// menu is where the person is in the list of commands. What it lists comes
// from the line, so it is never a mode: writing changes it.
type menu struct {
	at     int
	closed bool // Esc closed it, until the line changes
}

// offered returns the commands that the line is the beginning of.
func (m *model) offered() []string {
	line := m.input.Value()
	if m.menu.closed || m.help || m.choosing || m.judging.open || m.asked() || !strings.HasPrefix(line, "/") {
		return nil
	}
	var found []string
	for _, name := range commands {
		if strings.HasPrefix(name, line) {
			found = append(found, name)
		}
	}
	return found
}

// pressedMenu handles a key while commands are listed. It reports false for a
// key that is not for the list.
func (m *model) pressedMenu(key string) (tea.Cmd, bool) {
	found := m.offered()
	if len(found) == 0 {
		return nil, false
	}
	at := min(m.menu.at, len(found)-1)
	name := found[at]
	switch key {
	case "up":
		m.menu.at = max(0, at-1)
	case "down":
		m.menu.at = min(at+1, len(found)-1)
	case "esc":
		m.menu.closed = true
	case "tab":
		m.complete(name)
	case "enter":
		if name == m.input.Value() {
			return nil, false // written in full: the line runs as it is
		}
		m.complete(name)
		if name != "/note" { // which needs its text first
			return m.enter(), true
		}
	default:
		return nil, false
	}
	return nil, true
}

func (m *model) complete(name string) {
	if name != "/verdict" {
		name += " " // something can come after it
	}
	m.input.SetValue(name)
	m.menu = menu{}
}

func (m *model) menuLines() []string {
	look, found := m.opts.Look, m.offered()
	var lines []string
	for i, name := range found {
		row := fmt.Sprintf("%-10s", name) + "  " + look.paint(dim, m.words.command(name))
		if i == min(m.menu.at, len(found)-1) {
			row = look.paint(accent, m.marks.Prompt) + " " + row
		} else {
			row = "  " + row
		}
		lines = append(lines, "  "+ansi.Truncate(row, max(0, m.inner()-2), m.marks.More))
	}
	return lines
}

// command says what a command does.
func (t text) command(name string) string {
	return map[string]string{"/lang": t.HelpLang, "/mode": t.HelpMode, "/note": t.HelpNote, "/verdict": t.HelpVerdict}[name]
}
