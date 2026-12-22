package tui

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

var (
	heading = regexp.MustCompile(`^ {0,3}#{1,6} +(.*\S)\s*$`)
	fence   = regexp.MustCompile("^( *)(`{3,})[^`]*$")
)

// prose draws what the model wrote. It reads the Markdown that has only one
// meaning: bold, code, headings and code blocks. A mark with no pair stays as
// text: it may have been written on purpose.
func (m *model) prose(text string, width int) []string {
	var lines []string
	blank := false // a blank line is due before the next text
	add := func(more ...string) {
		if blank && len(lines) > 0 {
			lines = append(lines, "")
		}
		lines, blank = append(lines, more...), false
	}
	indent, open := "", "" // of the code block being read
	for _, line := range strings.Split(text, "\n") {
		if open != "" {
			if end := strings.TrimSpace(line); len(end) >= len(open) && strings.Trim(end, "`") == "" {
				open = ""
				continue
			}
			for i := 0; i < len(indent) && strings.HasPrefix(line, " "); i++ {
				line = line[1:]
			}
			add(m.literal(line, width)...)
			continue
		}
		if f := fence.FindStringSubmatch(line); f != nil {
			indent, open = f[1], f[2]
			continue
		}
		if strings.TrimSpace(line) == "" {
			blank = true
			continue
		}
		base := plain
		if h := heading.FindStringSubmatch(line); h != nil {
			line, base = h[1], strong
		}
		add(m.styled(inline([]rune(line), base), min(width, proseWidth))...)
	}
	return lines
}

// literal draws a line of a code block. It is not wrapped by words: a mark goes
// before what continues it, or half a command would look like a whole one.
func (m *model) literal(line string, width int) []string {
	pieces := strings.Split(ansi.Hardwrap(line, max(1, width-2), true), "\n")
	for i, piece := range pieces {
		mark := m.marks.Bar
		if i > 0 {
			mark = m.marks.More
		}
		pieces[i] = strings.TrimRight(m.opts.Look.paint(dim, mark)+" "+piece, " ")
	}
	return pieces
}

// letter is one character and how it is drawn.
type letter struct {
	r    rune
	role role
}

// inline takes the marks of bold and code out of a line.
func inline(line []rune, base role) []letter {
	var out []letter
	for i := 0; i < len(line); {
		n := run(line[i:], '`')
		if n > 0 {
			if end := closing(line, i+n, n); end > 0 {
				for _, r := range trimPair(line[i+n : end]) {
					out = append(out, letter{r, accent})
				}
				i = end + n
				continue
			}
		} else if run(line[i:], '*') >= 2 && (i == 0 || !joined(line[i-1])) {
			if end := closingBold(line, i+2); end > 0 {
				out = append(out, inline(line[i+2:end], strong)...)
				i = end + 2
				continue
			}
		}
		for range max(1, n) { // all the backticks of an unpaired run
			out = append(out, letter{line[i], base})
			i++
		}
	}
	return out
}

// run counts how many times c is repeated at the start of s.
func run(s []rune, c rune) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// closing finds the n backticks that end the code that starts at from, or 0.
func closing(line []rune, from, n int) int {
	for i := from; i < len(line); {
		got := run(line[i:], '`')
		if got == n && i > from {
			return i
		}
		i += max(1, got)
	}
	return 0
}

// closingBold finds the ** that ends the bold that starts at from, or 0. Code
// in between is skipped: its stars are its own.
func closingBold(line []rune, from int) int {
	if from >= len(line) || unicode.IsSpace(line[from]) || line[from] == '*' && run(line[from:], '*') > 1 {
		return 0
	}
	for i := from; i < len(line); {
		if n := run(line[i:], '`'); n > 0 {
			if end := closing(line, i+n, n); end > 0 {
				i = end
			}
			i += n
			continue
		}
		if i > from && run(line[i:], '*') >= 2 && !unicode.IsSpace(line[i-1]) && (i+2 == len(line) || !joined(line[i+2])) {
			return i
		}
		i++
	}
	return 0
}

// joined reports whether stars next to r are part of a path or a sum.
func joined(r rune) bool { return r == '/' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// trimPair drops the one space that keeps a backtick in code from its marks.
func trimPair(code []rune) []rune {
	if n := len(code); n > 2 && code[0] == ' ' && code[n-1] == ' ' {
		return code[1 : n-1]
	}
	return code
}

// styled wraps the text first and paints each line after, so that no style
// changes a width or runs into the next line.
func (m *model) styled(text []letter, width int) []string {
	var bare strings.Builder
	for _, l := range text {
		bare.WriteRune(l.r)
	}
	lines := m.wrap(bare.String(), width)
	next := 0
	for i, line := range lines {
		var out, part strings.Builder
		now := plain
		for _, r := range line {
			for next < len(text)-1 && text[next].r != r { // spaces the wrap dropped
				next++
			}
			if role := text[next].role; role != now {
				out.WriteString(m.opts.Look.paint(now, part.String()))
				part.Reset()
				now = role
			}
			part.WriteRune(r)
			next = min(next+1, len(text)-1)
		}
		lines[i] = out.String() + m.opts.Look.paint(now, part.String())
	}
	return lines
}
