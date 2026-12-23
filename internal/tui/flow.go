package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/aguinelo/dcode/internal/protocol"
)

const (
	proseWidth   = 100 // longer lines are hard to read
	labelWidth   = 10  // of a tool's name
	shownFailure = 10  // lines of a failed call, until the person opens it
)

// flow draws the conversation. Between two items there is one blank line, and
// the actions of a turn stay together.
func (m *model) flow() []string {
	if len(m.talk.entries) == 0 {
		return m.welcome()
	}
	var lines []string
	add := func(item []string, joined bool) {
		if len(item) == 0 {
			return
		}
		if len(lines) > 0 && !joined {
			lines = append(lines, "")
		}
		lines = append(lines, item...)
	}
	for start := 0; start < len(m.talk.entries); {
		end := start + 1
		for end < len(m.talk.entries) && m.talk.entries[end].kind != fromPerson {
			end++
		}
		turn := m.talk.entries[start:end]
		if m.folds(turn) {
			m.folded(turn, add)
		} else {
			for i := range turn {
				add(m.draw(&turn[i]), i > 0 && m.joins(&turn[i-1], &turn[i]))
			}
		}
		start = end
	}
	return lines
}

// joins reports whether an item goes right under the one before it: an action
// after another, and the answer to a question about it.
func (m *model) joins(before, e *entry) bool {
	acts := func(e *entry) bool {
		return e.kind == toolCall || e.kind == question && !m.expanded && m.talk.asking() != e
	}
	return acts(before) && acts(e)
}

// folds reports whether a turn is shown as its question and its answer. Only a
// turn that finished well is: anything else needs its steps to be understood.
func (m *model) folds(turn []entry) bool {
	if m.expanded || turn[0].kind != fromPerson || !turn[0].done || !turn[0].ok {
		return false
	}
	for _, e := range turn {
		if e.kind == toolCall {
			return true
		}
	}
	return false
}

func (m *model) folded(turn []entry, add func(item []string, joined bool)) {
	add(m.draw(&turn[0]), false)
	calls, answer := 0, -1
	for i, e := range turn {
		switch e.kind {
		case fromModel:
			answer = i
		case toolCall:
			calls++
		}
	}
	after := false
	for i := range turn {
		e := &turn[i]
		// What still failed when the turn ended is not hidden by a summary.
		if e.kind == failure || e.kind == toolCall && e.done && !e.ok && !fixed(turn[i+1:], *e) {
			add(m.draw(e), after && e.kind == toolCall)
			after = e.kind == toolCall
		}
	}
	for i := range turn {
		if turn[i].keep || i == answer {
			add(m.draw(&turn[i]), false)
		}
	}
	took := m.duration(turn[0].ended.Sub(turn[0].started))
	summary := fmt.Sprintf(m.words.Action, took)
	if calls > 1 {
		summary = fmt.Sprintf(m.words.Actions, calls, took)
	}
	if turn[0].verified {
		summary += ", " + m.words.Verified
	}
	add([]string{"  " + m.opts.Look.paint(dim, m.marks.Folded+" "+summary)}, answer >= 0)
	if last := &turn[len(turn)-1]; last.kind == ending {
		add(m.draw(last), true)
	}
}

// fixed reports whether the same call worked later in the turn.
func fixed(later []entry, call entry) bool {
	for _, e := range later {
		if e.kind == toolCall && e.ok && e.tool == call.tool && e.target == call.target {
			return true
		}
	}
	return false
}

// draw returns the lines of one entry, drawing it again only if it can have
// changed.
func (m *model) draw(e *entry) []string {
	width := m.inner()
	if e.drawn.lines != nil && e.drawn.width == width && e.drawn.open == m.expanded {
		return e.drawn.lines
	}
	lines := m.drawEntry(e, width)
	if e.done || e.kind != toolCall && e.kind != question {
		e.drawn = drawn{lines, width, m.expanded}
	}
	return lines
}

func (m *model) drawEntry(e *entry, width int) []string {
	look := m.opts.Look
	switch e.kind {
	case fromPerson:
		return marked(look.paint(accent, m.marks.Prompt), m.wrap(e.text, width-2), look, strong)
	case fromModel:
		return marked(" ", m.prose(e.text, width-2), look, plain)
	case failure:
		return marked(look.paint(bad, m.marks.Fail), m.wrap(e.text, width-2), look, bad)
	case ending:
		reason := e.text
		switch reason {
		case protocol.ReasonInterrupted:
			reason = m.words.Interrupted
		case protocol.ReasonRefused:
			reason = m.words.Refused
		case protocol.ReasonDaemonRestart:
			reason = m.words.Restarted
		case protocol.ReasonMaxIterations:
			reason = m.words.TooManyRounds
		case protocol.ReasonRepeatLoop:
			reason = m.words.Repeated
		case protocol.ReasonMaxTokens:
			reason = m.words.CutAnswer
		case protocol.ReasonIncomplete:
			reason = m.words.StillFails
		case protocol.ReasonUnverified:
			reason = m.words.NotChecked
			if e.ok {
				reason = m.words.NoCheck
			}
		}
		return marked(" ", m.wrap(reason, width-2), look, dim)
	case question:
		return m.drawQuestion(e, width)
	}

	mark, r := m.marks.Spinner[m.frame%len(m.marks.Spinner)], accent
	switch {
	case e.done && e.ok:
		mark, r = m.marks.Done, good
	case e.done:
		mark, r = m.marks.Fail, bad
	case !m.talk.running:
		mark, r = " ", dim // it never ended, and nothing is running it
	}
	label, _ := m.words.tool(e.tool)
	label += strings.Repeat(" ", max(1, labelWidth-ansi.StringWidth(label)))
	result := m.result(e)
	room := width - 2 - ansi.StringWidth(label)
	if result != "" {
		room -= ansi.StringWidth(result) + 2
	}
	row := look.paint(r, mark) + " " + label + m.shorten(e.target, e.path, room)
	lines := []string{spread(row, look.paint(dim, result), width)}

	failed := e.done && !e.ok
	if e.text == "" || !failed && !m.expanded {
		return lines
	}
	body, more := m.wrap(e.text, width-2-labelWidth), 0
	if !m.expanded && len(body) > shownFailure {
		body, more = body[:shownFailure], len(body)-shownFailure
	}
	bodyRole := dim
	if failed {
		bodyRole = bad
	}
	indent := strings.Repeat(" ", 2+labelWidth)
	for _, line := range body {
		lines = append(lines, indent+look.paint(bodyRole, line))
	}
	if more > 0 {
		lines = append(lines, indent+look.paint(dim, fmt.Sprintf(m.words.MoreLines, more)))
	}
	return lines
}

// drawQuestion shows the whole command while it waits for an answer, and in
// the detailed view. After the answer, the line of the call already names it.
func (m *model) drawQuestion(e *entry, width int) []string {
	look, waits := m.opts.Look, m.talk.asking() == e
	answer := m.words.Denied
	switch {
	case e.ok:
		answer = m.words.Allowed
	case e.late:
		answer = m.words.NoAnswer
	}
	indent := strings.Repeat(" ", 2+labelWidth)
	if !waits && !m.expanded {
		return []string{indent + look.paint(dim, answer)}
	}
	lines := m.wholeCommand(e, width)
	if !waits {
		return append(lines, "  "+look.paint(dim, answer))
	}
	keys := m.words.Answers
	if !m.sawCommand() {
		keys = m.words.ReadFirst
	}
	for _, line := range m.wrap(keys, width-2) {
		lines = append(lines, "  "+line)
	}
	return lines
}

// question says what a yes would allow.
func (w text) question(e *entry) string {
	reads := e.about == protocol.BoundaryRead || e.about == protocol.BoundaryRuleRead
	switch {
	case e.file && reads:
		return w.MayRead
	case e.file:
		return w.MayWrite
	case e.about == protocol.BoundaryNetwork:
		return w.MayNetwork
	case e.about == protocol.BoundaryWrite:
		return w.MayEscape
	}
	return w.MayRun
}

// wholeCommand is the question and every character of its command. A mark goes
// before what continues the line above, where no command can write one: two
// commands never look like one that did not fit.
func (m *model) wholeCommand(e *entry, width int) []string {
	look := m.opts.Look
	var lines []string
	for i, line := range m.wrap(m.words.question(e), width-2) {
		mark := " "
		if i == 0 {
			mark = look.paint(accent, m.marks.Ask)
		}
		lines = append(lines, mark+" "+look.paint(strong, line))
	}
	for _, command := range strings.Split(exposed(e.text, look.ASCII), "\n") {
		for i, piece := range strings.Split(ansi.Hardwrap(command, max(1, width-4), true), "\n") {
			mark := "    "
			if i > 0 {
				mark = "  " + look.paint(dim, m.marks.More) + " "
			}
			lines = append(lines, mark+piece)
		}
	}
	return lines
}

// seen is which lines of a question were on the screen.
type seen struct {
	question string
	width    int // another width breaks the lines in other places
	lines    []bool
}

// watch notes what of the question is on the screen now.
func (m *model) watch() {
	if !m.asked() {
		return
	}
	q := m.talk.asking()
	if width := m.inner(); m.seen.question != q.id || m.seen.width != width {
		m.seen = seen{q.id, width, make([]bool, len(m.wholeCommand(q, width)))}
	}
	total, height := len(m.flow()), m.flowHeight()
	first, end := max(0, total-height), total
	if m.pinned && m.top < first {
		first, end = m.top, m.top+height-1 // the last line is a note
	}
	start := total - len(m.drawQuestion(q, m.inner()))
	for i := range m.seen.lines {
		if at := start + i; at >= first && at < end {
			m.seen.lines[i] = true
		}
	}
}

// sawCommand reports whether all of the question was on the screen.
func (m *model) sawCommand() bool {
	q := m.talk.asking()
	return q != nil && m.seen.question == q.id && m.seen.width == m.inner() && !slices.Contains(m.seen.lines, false)
}

// result says in a few words how a call ended.
func (m *model) result(e *entry) string {
	if !e.done {
		return ""
	}
	if !e.ok {
		return m.duration(e.ended.Sub(e.started))
	}
	var parts []string
	switch n := strings.Count(e.text, "\n") + 1; {
	case e.text == "":
	case n == 1:
		parts = append(parts, m.words.Line)
	default:
		parts = append(parts, fmt.Sprintf(m.words.Lines, n))
	}
	if e.cut {
		parts = append(parts, m.words.Cut)
	}
	return strings.Join(parts, ", ")
}

// welcome is what a new conversation shows until something is asked. A
// conversation being read back shows nothing instead: it has a past.
func (m *model) welcome() []string {
	if !m.fresh || m.talk.session.ID == "" {
		return nil
	}
	look := m.opts.Look
	lines := []string{
		"  " + look.paint(strong, "dcode") + " " + look.paint(dim, m.opts.Version),
	}
	for _, line := range m.wrap(fmt.Sprintf(m.words.Ask, m.opts.Place), m.inner()-2) {
		lines = append(lines, "  "+line)
	}
	for i, c := range m.list[:min(2, len(m.list))] {
		if i == 0 {
			lines = append(lines, "")
		}
		age := m.age(c.LastActivity)
		age += strings.Repeat(" ", max(1, labelWidth-ansi.StringWidth(age)))
		lines = append(lines, "  "+look.paint(dim, age)+m.shorten(oneLine(c.Title), false, m.inner()-2-ansi.StringWidth(age)))
	}
	return lines
}

// marked puts a mark before the first line and aligns the others with it.
func marked(mark string, text []string, look Look, r role) []string {
	lines := make([]string, len(text))
	for i, line := range text {
		if i > 0 {
			mark = " "
		}
		lines[i] = strings.TrimRight(mark+" "+look.paint(r, line), " ")
	}
	return lines
}

func (m *model) wrap(s string, width int) []string {
	return strings.Split(ansi.Wrap(s, max(1, width), ""), "\n")
}

// shorten cuts s to width. The end of a path says more than its start, and the
// start of anything else says more than its end.
func (m *model) shorten(s string, path bool, width int) string {
	if width <= 0 {
		return ""
	}
	if over := ansi.StringWidth(s) - width; path && over > 0 {
		return ansi.TruncateLeft(s, over+1, m.marks.More)
	}
	return ansi.Truncate(s, width, m.marks.More)
}

// spread puts left and right at the two ends of a line. If both do not fit,
// left is cut.
func spread(left, right string, width int) string {
	if right == "" {
		return left
	}
	left = ansi.Truncate(left, max(0, width-ansi.StringWidth(right)-1), "")
	return left + strings.Repeat(" ", max(0, width-ansi.StringWidth(left)-ansi.StringWidth(right))) + right
}

func (m *model) duration(d time.Duration) string {
	d = max(0, d)
	if d < time.Minute {
		return strings.Replace(fmt.Sprintf("%.1f s", d.Truncate(100*time.Millisecond).Seconds()), ".", m.words.Decimal, 1)
	}
	return fmt.Sprintf("%d min %d s", int(d.Minutes()), int(d.Seconds())%60)
}

func (m *model) age(at time.Time) string {
	switch d := m.opts.Now().Sub(at); {
	case d < time.Minute:
		return m.words.Now
	case d < time.Hour:
		return fmt.Sprintf(m.words.Minutes, int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf(m.words.Hours, int(d.Hours()))
	case d < 48*time.Hour:
		return m.words.Yesterday
	default:
		return fmt.Sprintf(m.words.Days, int(d.Hours())/24)
	}
}
