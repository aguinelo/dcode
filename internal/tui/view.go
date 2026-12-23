package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aguinelo/dcode/internal/protocol"
)

const (
	boxSides    = 6 // columns the input box takes besides the text
	shownQueued = 3
	shownFolder = 24              // columns
	doneShown   = 3 * time.Second // over a running turn
)

func (m *model) margin() int {
	if m.width < 40 {
		return 0
	}
	return 2
}

func (m *model) inner() int { return max(1, m.width-2*m.margin()) }

// layout gives the input the size it has on this screen. It leaves at least
// a few lines to the conversation while the terminal has them.
func (m *model) layout() {
	m.input.MaxHeight = max(1, min(maxInputLines, m.height-7))
	m.input.SetWidth(max(1, m.inner()-boxSides))
}

// View draws the whole screen: exactly the terminal's lines, none too wide.
func (m *model) View() tea.View {
	bottom, x, y := m.bottom()
	height := max(0, m.height-len(bottom))
	lines := append(m.above(height), bottom...)
	y += height
	if cut := len(lines) - m.height; cut > 0 {
		lines, y = lines[cut:], y-cut
	}
	margin := strings.Repeat(" ", m.margin())
	for i, line := range lines {
		if line != "" {
			line = ansi.Truncate(margin+m.ascii(line), m.width, "")
		}
		lines[i] = line
	}

	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	v.WindowTitle = m.title()
	if x += m.margin(); !m.help && !m.asked() && !m.judging.open && y >= 0 && y < m.height && x < m.width {
		v.Cursor = tea.NewCursor(x, y)
	}
	return v
}

func (m *model) title() string {
	for _, e := range m.talk.entries {
		if e.kind == fromPerson {
			return m.ascii("dcode · " + ansi.Truncate(oneLine(e.text), 60, m.marks.More))
		}
	}
	return "dcode"
}

// flowHeight is how many lines the conversation has.
func (m *model) flowHeight() int {
	bottom, _, _ := m.bottom()
	return max(0, m.height-len(bottom))
}

// above draws what is above the input, in exactly height lines.
func (m *model) above(height int) []string {
	if height == 0 {
		return nil
	}
	var lines []string
	switch {
	case m.help:
		lines = m.helpLines()
	case m.choosing:
		lines = m.listLines(height)
	default:
		lines = m.flow()
		if m.pinned && m.top < len(lines)-height {
			end := m.top + height - 1
			note := m.opts.Look.paint(dim, fmt.Sprintf(m.words.Below, len(lines)-end))
			return append(append([]string{}, lines[m.top:end]...), "  "+note)
		}
	}
	lines = lines[max(0, len(lines)-height):]
	return append(make([]string, height-len(lines)), lines...)
}

// bottom draws what stays in place under the conversation, and says where in
// it the cursor is.
func (m *model) bottom() (lines []string, x, y int) {
	lines = append(lines, "")
	if !m.choosing {
		lines = append(lines, m.queueLines()...)
	}
	if m.judging.open {
		lines = append(lines, m.judgingLines()...)
	} else {
		lines = append(append(lines, m.activity()), m.menuLines()...)
	}

	rows, cx, cy := m.inputRows()
	look, width := m.opts.Look, m.inner()
	if width <= boxSides {
		return append(lines, rows...), cx, len(lines) + cy
	}
	rule := strings.Repeat(m.marks.Rule, width-2)
	lines = append(lines, look.paint(dim, m.marks.TopLeft+rule+m.marks.TopRight))
	x, y = cx+boxSides-2, len(lines)+cy
	for i, row := range rows {
		prompt := " "
		if i == 0 {
			prompt = look.paint(accent, m.marks.Prompt)
		}
		bar := look.paint(dim, m.marks.Bar)
		lines = append(lines, spread(bar+" "+prompt+" "+row, bar, width))
	}
	return append(lines, look.paint(dim, m.marks.BottomLeft+rule+m.marks.BottomRight), m.footer()), x, y
}

// inputRows draws the text being written: the message, or the filter while
// the list has the keyboard.
func (m *model) inputRows() (rows []string, x, y int) {
	look, width := m.opts.Look, max(1, m.inner()-boxSides)
	if m.choosing {
		text := m.words.Filter + " " + m.filter
		if over := ansi.StringWidth(text) - (width - 1); over > 0 {
			text = ansi.TruncateLeft(text, over, "")
			return []string{text}, ansi.StringWidth(text), 0
		}
		return []string{look.paint(dim, m.words.Filter) + " " + m.filter}, ansi.StringWidth(text), 0
	}
	if m.input.Value() == "" {
		hint := m.words.Placeholder
		if m.talk.running {
			hint = m.words.PlaceholderBusy
		}
		if m.asked() || m.judging.open {
			hint = m.words.AnswerFirst
		}
		return []string{look.paint(dim, ansi.Truncate(hint, width, ""))}, 0, 0
	}
	for _, row := range strings.Split(ansi.Strip(m.input.View()), "\n") {
		rows = append(rows, strings.TrimRight(row, " "))
	}
	if c := m.input.Cursor(); c != nil {
		x, y = c.X, c.Y
	}
	return rows, min(x, width), y
}

func (m *model) queueLines() []string {
	var lines []string
	for i, text := range m.queue {
		if i == shownQueued {
			lines = append(lines, m.opts.Look.paint(dim, "  "+fmt.Sprintf(m.words.MoreDown, len(m.queue)-i)))
			break
		}
		hint := ""
		if i == 0 {
			hint = m.words.QueueHint
		}
		lines = append(lines, m.waitingLine(text, hint))
	}
	if len(m.parked) > 0 {
		lines = append(lines, m.waitingLine(strings.Join(m.parked, " "), m.words.Parked))
	}
	return lines
}

func (m *model) waitingLine(text, hint string) string {
	room := m.inner() - 2 - ansi.StringWidth(hint) - 2
	return m.opts.Look.paint(dim, spread(m.marks.Prompt+" "+m.shorten(oneLine(text), false, room), hint, m.inner()))
}

// activity is the line that says what is happening now. It is there even when
// empty, so the input does not move when a turn starts.
func (m *model) activity() string {
	look := m.opts.Look
	right := ""
	if m.talk.running {
		stop := m.words.Stop
		if m.interrupting {
			stop = m.words.Interrupting
		}
		right = look.paint(dim, m.duration(m.opts.Now().Sub(m.talk.started))+"   "+stop)
	}
	room := m.inner() - 4 - ansi.StringWidth(right)
	left := ""
	switch {
	case m.quitting:
		left = "  " + m.words.QuitAgain
	case m.problem != "":
		left = look.paint(bad, m.marks.Fail+" "+m.shorten(oneLine(m.problem), false, room))
	case m.link != nil:
		left = look.paint(bad, m.marks.Fail+" "+m.words.Disconnected)
	case m.done != "" && (!m.talk.running || m.opts.Now().Sub(m.doneAt) < doneShown):
		left = look.paint(good, m.marks.Done) + " " + m.done
	case m.talk.running:
		doing, target := m.words.Working, ""
		if m.talk.asking() != nil {
			doing = m.words.Waiting
		} else if c := m.talk.current(); c != nil {
			_, doing = m.words.tool(c.tool)
			target = " " + m.shorten(c.target, c.path, room-ansi.StringWidth(doing)-1)
		}
		if m.opts.NoVerbs {
			doing, target = "", strings.TrimSpace(target)
		}
		left = look.paint(accent, m.marks.Spinner[m.frame%len(m.marks.Spinner)]) + " " + doing + target
	case m.notice != "":
		left = "  " + look.paint(dim, m.notice)
	case m.waiting, m.follow != nil && m.talk.session.ID == "":
		left = "  " + look.paint(dim, m.words.Opening)
	}
	return spread(left, right, m.inner())
}

// footer names the keys, the folder and what is answering. The keys give way
// first, then the folder: that a script is not a model has to be on screen at
// any width.
func (m *model) footer() string {
	look := m.opts.Look
	right, shown := m.talk.session.Model, dim
	if right == protocol.ScriptedModel {
		right, shown = m.words.Scripted, plain
	}
	mode, r := m.badge()
	width := ansi.StringWidth(right)
	right = look.paint(shown, right)
	if mode != "" {
		width += ansi.StringWidth(mode) + 3
		right = look.paint(r, mode) + "   " + right
	}
	folder := m.shorten(oneLine(filepath.Base(m.opts.Workspace)), false, shownFolder)
	if w := ansi.StringWidth(folder) + 3; w+width <= m.inner()-2 {
		width += w
		right = look.paint(dim, folder) + "   " + right
	}
	hint := m.words.Hint
	if m.judging.open {
		hint = m.words.NoVerdict
	} else if m.choosing {
		hint = m.words.ListHint
	} else if m.asked() {
		hint = "" // the question says its own keys
	} else if len(m.offered()) > 0 {
		hint = m.words.MenuHint
	}
	room, left := m.inner()-2-width-3, ""
	for _, part := range strings.Split(hint, "   ") {
		if left != "" {
			part = left + "   " + part
		}
		if ansi.StringWidth(part) > room {
			break
		}
		left = part
	}
	if left != "" {
		left = "  " + look.paint(dim, left)
	}
	return spread(left, right, m.inner())
}

// listLines draws the conversations around the chosen one.
func (m *model) listLines(height int) []string {
	look, found := m.opts.Look, m.matches()
	lines := []string{"  " + look.paint(strong, m.words.Continue), ""}
	if len(found) == 0 {
		return append(lines, "  "+m.words.NoMatch)
	}
	const each = 3 // title, details, blank
	fits := max(1, (height-len(lines)+1)/each)
	if fits < len(found) {
		fits = max(1, (height-len(lines)-1)/each)
	}
	first := max(0, m.chosen-fits+1)
	last := min(len(found), first+fits)
	for i, c := range found[first:last] {
		if i > 0 {
			lines = append(lines, "")
		}
		mark, r, age := " ", plain, m.age(c.LastActivity)
		if first+i == m.chosen {
			mark, r = look.paint(accent, m.marks.Prompt), strong
		}
		title := m.shorten(oneLine(c.Title), false, m.inner()-2-ansi.StringWidth(age)-2)
		details := m.words.Turn
		if c.Turns != 1 {
			details = fmt.Sprintf(m.words.Turns, c.Turns)
		}
		if c.ID == m.talk.session.ID {
			details += "   " + m.words.Open
		}
		lines = append(lines, spread(mark+" "+look.paint(r, title), look.paint(dim, age), m.inner()), "  "+look.paint(dim, details))
	}
	var more []string
	if first > 0 {
		more = append(more, fmt.Sprintf(m.words.MoreUp, first))
	}
	if rest := len(found) - last; rest > 0 {
		more = append(more, fmt.Sprintf(m.words.MoreDown, rest))
	}
	if len(more) > 0 {
		lines = append(lines, "", "  "+look.paint(dim, strings.Join(more, "   ")))
	}
	return lines
}

func (m *model) helpLines() []string {
	var lines []string
	for _, row := range [][2]string{
		{"Enter", m.words.HelpSend},
		{"Shift+Enter  Alt+Enter  ^J", m.words.HelpNewline},
		{"^C", m.words.HelpStop},
		{"Esc", m.words.HelpQueue},
		{"Tab", m.words.HelpExpand},
		{"Shift+Tab", m.words.HelpNextMode},
		{"^R", m.words.HelpSessions},
		{"PgUp  PgDn  ↑  ↓", m.words.HelpScroll},
		{"Home  End", m.words.HelpEnds},
		{"^D", m.words.HelpQuit},
		{"/note", m.words.HelpNote},
		{"/verdict", m.words.HelpVerdict},
		{"/lang", m.words.HelpLang},
		{"/mode", m.words.HelpMode},
	} {
		lines = append(lines, fmt.Sprintf("  %-28s%s", row[0], row[1]))
	}
	return append(lines, "", "  "+m.opts.Look.paint(dim, m.words.HelpClose))
}

// ascii replaces what a terminal without Unicode cannot draw. What has no
// equivalent becomes one question mark per cell, so nothing moves.
func (m *model) ascii(s string) string {
	if !m.opts.Look.ASCII {
		return s
	}
	var b strings.Builder
	for _, r := range toASCII.Replace(s) {
		if r > 127 {
			b.WriteString(strings.Repeat("?", ansi.StringWidth(string(r))))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
