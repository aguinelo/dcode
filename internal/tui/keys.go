package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

func (m *model) pressed(msg tea.KeyPressMsg) tea.Cmd {
	now := m.opts.Now()
	settled := now.Sub(m.busy) >= calm
	m.busy = now
	warned := m.quitting
	m.quitting, m.problem, m.done = false, "", ""
	key := msg.String()
	if m.judging.open {
		return m.pressedJudging(key)
	}
	if key == "ctrl+d" {
		return m.quit()
	}
	if m.help {
		m.help = false
		return nil
	}
	if m.choosing {
		return m.pressedChoosing(key, msg)
	}

	empty := m.input.Value() == ""
	if m.asked() {
		return m.pressedAsked(key, settled)
	}
	if cmd, ours := m.pressedMenu(key); ours {
		return cmd
	}
	switch key {
	case "enter":
		return m.enter()
	case "ctrl+c":
		return m.stop(empty, warned)
	case "ctrl+r":
		if len(m.list) > 0 {
			m.choose()
		} else {
			m.wantList = true
		}
		return m.loadList(false)
	case "esc":
		m.queueToLine()
	case "tab":
		m.expanded = !m.expanded
	case "shift+tab":
		return m.nextMode()
	case "pgup", "pgdown", "home", "end":
		m.move(key)
	default:
		switch {
		case empty && key == "?":
			m.help = true
		case empty && key == "up":
			m.scroll(-1)
		case empty && key == "down":
			m.scroll(1)
		default:
			return m.edit(msg)
		}
	}
	return nil
}

func (m *model) move(key string) {
	switch page := max(1, m.flowHeight()-2); key {
	case "pgup":
		m.scroll(-page)
	case "pgdown":
		m.scroll(page)
	case "home":
		m.pinned, m.top = true, 0
	case "end":
		m.pinned = false
	}
}

// asked reports whether a question has the keyboard.
func (m *model) asked() bool { return !m.help && !m.choosing && m.talk.asking() != nil }

// calm is how long the keyboard has to be quiet, and the question on screen,
// before a key answers it. Without it, someone in the middle of a word when the
// question comes would approve a command by writing an "a".
const calm = 500 * time.Millisecond

// pressedAsked handles a key while a question waits. Nothing typed reaches the
// input, and only one key says yes.
func (m *model) pressedAsked(key string, settled bool) tea.Cmd {
	decision := protocol.DecisionDeny
	switch key {
	case "a":
		decision = protocol.DecisionAllow
	case "d", "enter", "esc":
	case "ctrl+c":
		return m.stop(false, false)
	case "tab":
		m.expanded = !m.expanded
		return nil
	case "up":
		m.scroll(-1)
		return nil
	case "down":
		m.scroll(1)
		return nil
	default:
		m.move(key)
		return nil
	}
	q := m.talk.asking().id
	if !settled || m.answering == q || decision == protocol.DecisionAllow && !m.sawCommand() {
		return nil
	}
	m.answering = q
	id := m.talk.session.ID
	return func() tea.Msg { return answeredMsg{q, m.opts.Daemon.Resolve(m.ctx, id, q, decision)} }
}

func (m *model) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	before := m.input.Value()
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before {
		m.menu = menu{}
	}
	return cmd
}

func (m *model) enter() tea.Cmd {
	text := strings.TrimSpace(m.input.Value())
	if text == "" {
		return nil
	}
	if cmd, ours := m.command(text); ours {
		return cmd
	}
	m.input.Reset()
	m.queue = append(m.queue, text)
	if m.homeless() {
		return m.create()
	}
	return m.sendQueue()
}

// stop does the nearest thing ^C can mean: end the turn, clear the line, or
// quit, which takes a second press because the first may be a reflex.
func (m *model) stop(empty, warned bool) tea.Cmd {
	switch {
	case m.talk.running:
		if m.interrupting {
			return nil
		}
		m.interrupting = true
		id := m.talk.session.ID
		return func() tea.Msg { return interruptedMsg{m.opts.Daemon.Interrupt(m.ctx, id)} }
	case !empty:
		m.input.Reset()
	case warned:
		return m.quit()
	default:
		m.quitting = true
	}
	return nil
}

func (m *model) scroll(lines int) {
	last := max(0, len(m.flow())-m.flowHeight())
	if !m.pinned {
		m.top = last
	}
	m.top = max(0, min(m.top+lines, last))
	m.pinned = m.top < last
}

// choose gives the keyboard to the list. An empty list does not take it.
func (m *model) choose() {
	if len(m.list) == 0 {
		return
	}
	m.choosing, m.filter, m.chosen = true, "", 0
	if m.follow == nil {
		m.waiting = false // for the person now, not for the daemon
		m.opening++
	}
	for i, c := range m.list {
		if c.ID == m.talk.session.ID {
			m.chosen = i
		}
	}
}

func (m *model) pressedChoosing(key string, msg tea.KeyPressMsg) tea.Cmd {
	found := m.matches()
	switch key {
	case "up":
		m.chosen = max(0, m.chosen-1)
	case "down":
		m.chosen = max(0, min(m.chosen+1, len(found)-1))
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			m.setFilter(string(r[:len(r)-1]))
		}
	case "enter":
		if len(found) == 0 {
			return nil
		}
		m.choosing = false
		if id := found[m.chosen].ID; id != m.talk.session.ID {
			return m.leave(func() tea.Cmd { return m.open(id, false) })
		}
	case "esc", "ctrl+c":
		if m.filter != "" && key == "esc" {
			m.setFilter("")
			return nil
		}
		m.choosing = false
		if m.homeless() {
			return m.create()
		}
	default:
		m.setFilter(m.filter + msg.Text)
	}
	return nil
}

func (m *model) setFilter(filter string) {
	if filter != m.filter {
		m.filter, m.chosen = filter, 0
	}
}

func (m *model) matches() []protocol.Conversation {
	if m.filter == "" {
		return m.list
	}
	var found []protocol.Conversation
	for _, c := range m.list {
		if strings.Contains(strings.ToLower(c.Title), strings.ToLower(m.filter)) {
			found = append(found, c)
		}
	}
	return found
}
