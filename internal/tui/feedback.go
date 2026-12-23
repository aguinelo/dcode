package tui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

// judging is the question of how the conversation went, while it is open.
type judging struct {
	open bool
	then func() tea.Cmd // what waits for the answer; nil if nothing does
}

type feedbackMsg struct {
	follow *follower
	undo   func()         // when it was not recorded
	done   string         // what to say when it was
	then   func() tea.Cmd // what waited for it
	err    error
}

// leave does what takes the person away from the conversation. If a file was
// changed and nobody said how it went, it asks first.
func (m *model) leave(then func() tea.Cmd) tea.Cmd {
	if !m.talk.changed || m.talk.running || m.sending || m.follow == nil || m.link != nil {
		return then()
	}
	m.help, m.choosing = false, false
	m.judging = judging{true, then}
	return nil
}

func (m *model) quit() tea.Cmd { return m.leave(func() tea.Cmd { return tea.Quit }) }

// pressedJudging handles a key while the question is open. A key that neither
// answers nor leaves keeps it open: closing would look like an answer recorded.
func (m *model) pressedJudging(key string) tea.Cmd {
	then := m.judging.then
	for i, v := range protocol.Verdicts {
		if key != fmt.Sprint(i+1) {
			continue
		}
		m.judging = judging{}
		changed, id := m.talk.changed, m.talk.session.ID
		m.talk.changed = false // so that leaving again does not ask again
		return m.tell(feedbackMsg{
			done: m.words.Judged + " " + m.words.verdict(v), then: then, undo: func() { m.talk.changed = m.talk.changed || changed && m.talk.session.ID == id },
		}, func(id string) error { return m.opts.Daemon.Judge(m.ctx, id, v) })
	}
	switch key {
	case "esc", "ctrl+c", "ctrl+d":
		m.judging = judging{}
		if then != nil {
			return then()
		}
	}
	return nil
}

// command does what a line that is for dcode says. It reports false for a line
// that is for the model.
func (m *model) command(text string) (tea.Cmd, bool) {
	name, rest := split(text)
	switch {
	case !looksLikeCommand(text):
		return nil, false
	case !isCommand(text): // the line stays, to be corrected
		m.problem = fmt.Sprintf(m.words.NoCommand, name, strings.Join(commands, ", "))
		return nil, true
	case name == "/lang":
		m.input.Reset()
		m.speak(rest)
		return nil, true
	case m.talk.session.ID == "":
		m.problem = m.words.NoTalkYet
		return nil, true
	case name == "/mode":
		m.input.Reset()
		return m.changeMode(rest), true
	case name == "/verdict":
		m.input.Reset()
		m.judging.open = true
		return nil, true
	case rest == "":
		m.problem = m.words.EmptyNote
		m.input.Reset()
		return nil, true
	}
	m.input.Reset()
	return m.tell(feedbackMsg{done: m.words.Noted, undo: func() { m.addToLine(text) }},
		func(id string) error { return m.opts.Daemon.Note(m.ctx, id, rest) }), true
}

// speak changes the language of the interface while this screen is open, or
// says which one it is. The model is not told: it answers in the language the
// person writes in.
func (m *model) speak(name string) {
	if name != "" {
		lang, ok := ParseLanguage(name)
		if !ok {
			m.problem = fmt.Sprintf(m.words.NoLang, name, strings.Join(Languages(), ", "))
			return
		}
		m.opts.Lang, m.words = lang, words(lang, m.opts.Look.ASCII)
		for i := range m.talk.entries {
			m.talk.entries[i].drawn = drawn{}
		}
	}
	m.done, m.doneAt = fmt.Sprintf(m.words.LangNow, m.opts.Lang), m.opts.Now()
}

func split(text string) (name, rest string) {
	text = strings.TrimSpace(text)
	if i := strings.IndexAny(text, " \t\n"); i >= 0 {
		return text[:i], strings.TrimSpace(text[i:])
	}
	return text, ""
}

// commands are in English in every language of the interface.
var commands = []string{"/lang", "/mode", "/note", "/verdict"}

func isCommand(text string) bool {
	name, _ := split(text)
	return slices.Contains(commands, name)
}

// looksLikeCommand reports whether text starts with a slash and a word. A path
// such as /usr/bin does not: it is for the model.
func looksLikeCommand(text string) bool {
	name, _ := split(text)
	word, slash := strings.CutPrefix(name, "/")
	return slash && word != "" && strings.IndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' }) < 0
}

func (m *model) tell(msg feedbackMsg, record func(id string) error) tea.Cmd {
	msg.follow = m.follow
	id := m.talk.session.ID
	return func() tea.Msg {
		msg.err = record(id)
		return msg
	}
}

func (m *model) told(msg feedbackMsg) tea.Cmd {
	switch {
	case msg.err != nil:
		m.problem = msg.err.Error()
		msg.undo()
	case msg.then == nil:
		m.done, m.doneAt = msg.done, m.opts.Now()
	case msg.follow == m.follow: // or the person has gone elsewhere already
		return msg.then()
	}
	return nil
}

func (m *model) judgingLines() []string {
	look := m.opts.Look
	now := ""
	if v := m.talk.verdict; v != "" {
		now = look.paint(dim, m.words.JudgedNow+" "+m.words.verdict(v))
	}
	var answers []string
	for i, v := range protocol.Verdicts {
		answers = append(answers, fmt.Sprintf("%d %s", i+1, m.words.verdict(v)))
	}
	lines := []string{spread("  "+look.paint(strong, m.words.HowDidItGo), now, m.inner())}
	for _, line := range m.wrap(strings.Join(answers, "   "), m.inner()-2) {
		lines = append(lines, "  "+line)
	}
	return lines
}

func (t text) verdict(v protocol.Verdict) string {
	return map[protocol.Verdict]string{
		protocol.VerdictSolved: t.Solved, protocol.VerdictFixed: t.Fixed, protocol.VerdictAbandoned: t.Abandoned,
	}[v]
}
