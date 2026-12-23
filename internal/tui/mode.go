package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

// modeChange is the mode the person asked for, until the daemon has it. One
// request goes at a time: two at once could arrive in the other order.
type modeChange struct {
	wanted, sent string
}

type modeMsg struct {
	follow *follower
	name   string
	err    error
}

// changeMode asks for a mode, or says which one it is. That it changed is only
// shown once the conversation says so.
func (m *model) changeMode(name string) tea.Cmd {
	switch {
	case name == "":
		m.sayMode(m.talk.session.Mode)
		return nil
	case !slices.Contains(protocol.Modes, name):
		m.problem = fmt.Sprintf(m.words.NoMode, name, strings.Join(protocol.Modes, ", "))
		return nil
	}
	m.mode.wanted = name
	return m.sendMode()
}

// nextMode goes from the least freedom to the most, and back to the least.
func (m *model) nextMode() tea.Cmd {
	if m.talk.session.ID == "" {
		m.problem = m.words.NoTalkYet
		return nil
	}
	now := m.mode.wanted
	if now == "" {
		now = m.talk.session.Mode
	}
	at := slices.Index(protocol.Modes, now)
	return m.changeMode(protocol.Modes[(at+1)%len(protocol.Modes)])
}

func (m *model) sendMode() tea.Cmd {
	if m.mode.sent != "" {
		return nil // its answer sends the latest
	}
	m.mode.sent = m.mode.wanted
	follow, id, name := m.follow, m.talk.session.ID, m.mode.wanted
	return func() tea.Msg { return modeMsg{follow, name, m.opts.Daemon.SetMode(m.ctx, id, name)} }
}

func (m *model) modeSet(msg modeMsg) tea.Cmd {
	if msg.follow != m.follow {
		return nil
	}
	m.mode.sent = ""
	if msg.err != nil {
		m.problem, m.mode.wanted = msg.err.Error(), ""
		return nil
	}
	if m.mode.wanted != msg.name {
		return m.sendMode()
	}
	m.mode.wanted = ""
	m.sayMode(msg.name)
	return nil
}

func (m *model) sayMode(name string) {
	does := map[string]string{"plan": m.words.PlanDoes, "assist": m.words.AssistDoes, "auto": m.words.AutoDoes}[name]
	m.done, m.doneAt = fmt.Sprintf(m.words.ModeNow, name, does), m.opts.Now()
	if does == "" {
		m.done = fmt.Sprintf(m.words.UnnamedMode, m.talk.session.SandboxMode, strings.Join(protocol.Modes, ", "))
	}
}

// badge is the mode of the conversation, as its events tell it. One with no
// name shows its sandbox.
func (m *model) badge() (string, role) {
	s := m.talk.session
	switch {
	case s.Mode == "auto" || s.SandboxMode == "full-access":
		return cmp.Or(s.Mode, s.SandboxMode), bad
	case s.Mode == "plan":
		return s.Mode, accent
	}
	return cmp.Or(s.Mode, s.SandboxMode), dim
}
