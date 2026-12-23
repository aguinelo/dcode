// Package tui is the terminal client. It holds no session state: what it shows
// comes from the events of the session, and opening it again shows the same.
package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

const (
	tickInterval  = 120 * time.Millisecond
	maxInputLines = 10
)

// Daemon is what the screen needs from the daemon.
type Daemon interface {
	Create(ctx context.Context, workspace string) (protocol.Session, error)
	Conversations(ctx context.Context, workspace string) ([]protocol.Conversation, error)
	Submit(ctx context.Context, id, text string) error
	Interrupt(ctx context.Context, id string) error
	Resolve(ctx context.Context, id, approvalID string, decision protocol.ApprovalDecision) error
	Note(ctx context.Context, id, text string) error
	Judge(ctx context.Context, id string, v protocol.Verdict) error
	SetMode(ctx context.Context, id, mode string) error
	Follow(ctx context.Context, id string, from uint64, onEvent func(protocol.Event), onLink func(error)) error
}

// Start is the conversation the screen opens with.
type Start int

const (
	StartNew      Start = iota
	StartLast           // the latest one in which something was asked
	StartChoosing       // the one the person picks from the list
)

// Options says what the screen shows and how.
type Options struct {
	Daemon    Daemon
	Workspace string // absolute path
	Place     string // the workspace as the person knows it; Workspace if empty
	Version   string
	Lang      string
	Look      Look
	NoVerbs   bool // the activity line does not say what is being done
	Start     Start
	Now       func() time.Time // time.Now if nil
	// Gone receives the reason when a daemon that lives inside this program
	// ends by itself. Nil if the daemon is another process.
	Gone <-chan error
}

type (
	createdMsg struct {
		opening int
		session protocol.Session
		err     error
	}
	listMsg struct {
		start bool // this is the list the opening waits for
		list  []protocol.Conversation
		err   error
	}
	submittedMsg struct {
		follow *follower
		text   string
		err    error
	}
	interruptedMsg struct{ err error }
	answeredMsg    struct {
		question string
		err      error
	}
	goneMsg struct{ err error }
	tickMsg struct{}
)

type model struct {
	ctx   context.Context
	opts  Options
	words text
	marks glyphs
	fatal error // why the program ended, if not because the person asked

	width, height int

	follow       *follower
	opening      int  // counts openings, so a late answer to an old one is dropped
	waiting      bool // a session is being created or looked for
	fresh        bool
	talk         transcript
	link         error // why there is no connection now
	sending      bool  // a turn was sent and has not started
	interrupting bool
	answering    string // the question whose answer was sent
	seen         seen
	busy         time.Time // the last key, or the last question to arrive
	ticking      bool
	frame        int

	input    textarea.Model
	queue    []string
	problem  string // the last thing that went wrong, until the next key
	done     string // what was just recorded, until the next key
	doneAt   time.Time
	parked   []string // text that waits for an empty line
	notice   string
	judging  judging
	menu     menu
	mode     modeChange
	quitting bool // ^C was pressed once on an empty line
	help     bool
	expanded bool

	pinned bool // the person scrolled up: top stays where it is
	top    int

	list     []protocol.Conversation
	wantList bool // ^R waits for a list that is not empty
	choosing bool
	chosen   int
	filter   string
}

func newModel(ctx context.Context, opts Options) *model {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Place == "" {
		opts.Place = opts.Workspace
	}
	in := textarea.New()
	in.Prompt = ""
	in.ShowLineNumbers = false
	in.EndOfBufferCharacter = ' '
	in.SetVirtualCursor(false)
	in.SetStyles(textarea.Styles{})
	in.CharLimit = 0
	in.DynamicHeight = true
	in.MaxHeight = maxInputLines
	in.MaxContentHeight = 1 << 20 // the box scrolls; nothing typed is refused
	in.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "alt+enter", "ctrl+j"))
	in.Focus()
	return &model{
		ctx: ctx, opts: opts, words: words(opts.Lang, opts.Look.ASCII), marks: opts.Look.glyphs(),
		width: 80, height: 24, input: in, waiting: true,
	}
}

func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.loadList(true)}
	if m.opts.Start == StartNew {
		cmds = []tea.Cmd{m.create(), m.loadList(false)}
	}
	if gone := m.opts.Gone; gone != nil {
		cmds = append(cmds, func() tea.Msg {
			select {
			case err := <-gone:
				return goneMsg{err}
			case <-m.ctx.Done():
				return nil
			}
		})
	}
	return tea.Batch(cmds...)
}

func (m *model) create() tea.Cmd {
	m.opening++
	m.waiting = true
	m.talk = transcript{}
	opening := m.opening
	return func() tea.Msg {
		s, err := m.opts.Daemon.Create(m.ctx, m.opts.Workspace)
		return createdMsg{opening, s, err}
	}
}

func (m *model) loadList(start bool) tea.Cmd {
	return func() tea.Msg {
		list, err := m.opts.Daemon.Conversations(m.ctx, m.opts.Workspace)
		return listMsg{start, list, err}
	}
}

// open leaves the current session and shows another one from its first event.
func (m *model) open(id string, fresh bool) tea.Cmd {
	if m.follow != nil {
		m.follow.cancel()
		m.queueToLine() // it was meant for the session being left
	}
	m.opening++
	m.talk, m.fresh, m.link, m.judging, m.mode = transcript{}, fresh, nil, judging{}, modeChange{}
	m.sending, m.interrupting, m.pinned, m.choosing, m.waiting = false, false, false, false, false
	m.follow = startFollowing(m.ctx, m.opts.Daemon, id)
	return m.follow.next
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.handle(msg)
	if len(m.parked) > 0 && m.input.Value() == "" {
		m.input.SetValue(m.parked[0])
		m.parked = m.parked[1:]
	}
	m.layout()
	m.watch()
	return m, cmd
}

func (m *model) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case createdMsg:
		if msg.opening != m.opening {
			return nil
		}
		if msg.err != nil {
			m.problem, m.waiting = msg.err.Error(), false
			return nil
		}
		return m.open(msg.session.ID, true)
	case listMsg:
		return m.listed(msg)
	case streamMsg:
		if msg.follow != m.follow {
			return nil
		}
		return m.streamed(msg.items)
	case submittedMsg:
		if msg.err == nil {
			return nil // turn.started says the rest
		}
		m.problem = msg.err.Error()
		m.addToLine(msg.text)
		if msg.follow == m.follow {
			m.sending = false
		}
	case interruptedMsg:
		if msg.err != nil {
			m.problem, m.interrupting = msg.err.Error(), false
		}
	case answeredMsg:
		if msg.err != nil && m.answering == msg.question {
			m.problem, m.answering = msg.err.Error(), ""
		}
	case feedbackMsg:
		return m.told(msg)
	case modeMsg:
		return m.modeSet(msg)
	case goneMsg:
		m.fatal = fmt.Errorf("the daemon stopped: %w", msg.err)
		return tea.Quit
	case tickMsg:
		m.ticking = false
		m.frame++
		return m.tick()
	case tea.PasteMsg:
		if m.asked() || m.judging.open {
			return nil
		}
		if m.choosing {
			m.setFilter(m.filter + oneLine(msg.Content))
			return nil
		}
		return m.edit(msg)
	case tea.KeyPressMsg:
		return m.pressed(msg)
	}
	return nil
}

func (m *model) listed(msg listMsg) tea.Cmd {
	if msg.err != nil {
		m.problem = msg.err.Error()
		m.wantList = false
		if msg.start {
			m.waiting = false
		}
		return nil
	}
	m.list = slices.DeleteFunc(msg.list, func(c protocol.Conversation) bool { return c.Title == "" })
	m.chosen = max(0, min(m.chosen, len(m.matches())-1))
	if m.wantList {
		m.wantList = false
		m.choose()
	}
	switch {
	case !msg.start:
		return nil
	case len(m.list) == 0:
		m.notice = m.words.NoneYet
		return m.create()
	case m.opts.Start == StartChoosing:
		m.choose()
		return nil
	}
	return m.open(m.list[0].ID, false)
}

func (m *model) streamed(items []streamItem) tea.Cmd {
	cmds := []tea.Cmd{m.follow.next}
	changed := false
	for _, item := range items {
		switch {
		case item.ended != nil:
			// The daemon refused: asking again would get the same answer.
			m.problem = item.ended.Error()
			m.follow = nil
			return nil
		case item.link != nil:
			m.link = item.link.err
			continue
		}
		m.talk.apply(item.event)
		switch item.event.Type {
		case protocol.EventTurnStarted:
			m.sending, m.notice, m.judging, changed = false, "", judging{}, true
		case protocol.EventApprovalRequired:
			m.pinned, m.help, m.choosing, m.judging, m.busy = false, false, false, judging{}, m.opts.Now()
		case protocol.EventTurnCompleted:
			m.interrupting, changed = false, true
			// After a turn that went wrong, what was queued may no longer be
			// what the person wants to say.
			if !wentWell(m.talk.reason) {
				m.queueToLine()
			}
		}
	}
	if changed {
		cmds = append(cmds, m.loadList(false))
	}
	return tea.Batch(append(cmds, m.sendQueue(), m.tick())...)
}

// homeless reports that there is no conversation and none is on its way.
func (m *model) homeless() bool {
	return m.follow == nil && !m.waiting
}

// tick keeps the screen moving while a turn runs, and only then.
func (m *model) tick() tea.Cmd {
	if m.ticking || !m.talk.running {
		return nil
	}
	m.ticking = true
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

// sendQueue sends all that waits as one turn, if the session can take it.
func (m *model) sendQueue() tea.Cmd {
	if len(m.queue) == 0 || m.talk.session.ID == "" || m.talk.running || m.sending {
		return nil
	}
	text := strings.Join(m.queue, "\n\n")
	m.queue, m.sending, m.pinned = nil, true, false
	follow, id := m.follow, m.talk.session.ID
	return func() tea.Msg {
		return submittedMsg{follow, text, m.opts.Daemon.Submit(m.ctx, id, text)}
	}
}

func (m *model) queueToLine() {
	if len(m.queue) > 0 {
		m.addToLine(strings.Join(m.queue, "\n\n"))
		m.queue = nil
	}
}

// addToLine puts text before what the person is writing now. A command and a
// message do not mix: the command would reach the model, or the message would
// become part of a note. Then text waits until the line is empty.
func (m *model) addToLine(text string) {
	if now := m.input.Value(); strings.TrimSpace(now) != "" {
		if looksLikeCommand(now) || looksLikeCommand(text) {
			m.parked = append(m.parked, text)
			return
		}
		text += "\n\n" + now
	}
	m.input.SetValue(text)
}
