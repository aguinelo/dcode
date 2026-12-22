// Package memory holds what dcode learned about a project and keeps for later
// conversations: short notes in a Markdown file that people read, review and
// commit with the rest of the project.
package memory

import (
	"fmt"
	"regexp"
	"strings"
)

// Path is where the notes are, from the root of the workspace.
const Path = ".dcode/memory.md"

const (
	// MaxBytes bounds the file.
	MaxBytes = 1 << 20

	// DefaultEntries is how many notes the prompt shows. It is a first guess,
	// to be changed with what use shows.
	DefaultEntries = 40

	maxShown = 64 << 10 // bytes of notes in the prompt, which every call sends
)

// Type is what kind of knowledge a note is. The list is closed.
type Type string

const (
	Gotcha     Type = "gotcha"     // it cost time and will again
	Decision   Type = "decision"   // a choice and its reason
	Convention Type = "convention" // how this project does it, written nowhere
)

// Known reports whether t is one of the types.
func (t Type) Known() bool { return t == Gotcha || t == Decision || t == Convention }

// Entry is one note. Date and Commit say when it was true; a note that a
// person wrote can have neither.
type Entry struct {
	Type    Type
	Subject string
	Body    string
	Date    string
	Commit  string
}

// String returns the note as the file has it.
func (e Entry) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s: %s\n", e.Type, e.Subject)
	if e.Date != "" {
		fmt.Fprintf(&b, "<!-- aprendido em %s", e.Date)
		if e.Commit != "" {
			b.WriteString(" · commit " + e.Commit)
		}
		b.WriteString(" -->\n")
	}
	if e.Body != "" {
		b.WriteString("\n" + e.Body + "\n")
	}
	return b.String()
}

var (
	heading = regexp.MustCompile(`^## (\w+): *(\S.*)$`)
	origin  = regexp.MustCompile(`^<!-- aprendido em (\d{4}-\d{2}-\d{2})(?: · commit ([0-9a-f]{4,64}))? -->$`)
)

// Parse reads the notes of a file, and the numbers of the lines where
// something that is not a note starts.
func Parse(text string) (entries []Entry, bad []int) {
	var open *Entry
	var body []string
	end := func() {
		if open == nil {
			return
		}
		for len(body) > 0 && body[0] == "" {
			body = body[1:]
		}
		if len(body) > 0 {
			if m := origin.FindStringSubmatch(body[0]); m != nil {
				open.Date, open.Commit, body = m[1], m[2], body[1:]
			}
		}
		open.Body = strings.TrimSpace(strings.Join(body, "\n"))
		entries = append(entries, *open)
		open = nil
	}
	known := false // whether the text outside a note was already reported
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		switch m := heading.FindStringSubmatch(line); {
		case m != nil && Type(m[1]).Known():
			end()
			open, body = &Entry{Type: Type(m[1]), Subject: m[2]}, nil
		case strings.HasPrefix(line, "## ") || line == "##":
			end()
			bad, known = append(bad, i+1), true
		case open != nil:
			body = append(body, line)
		case line == "" || strings.HasPrefix(line, "# ") || known:
		default:
			bad, known = append(bad, i+1), true
		}
	}
	end()
	return entries, bad
}

// Render writes the notes for the prompt: at most limit of them, the newest,
// which are the last of the file. It says what it left out. gone has the
// commits that the repository no longer has.
func Render(entries []Entry, bad []int, gone map[string]bool, limit int) string {
	if len(entries) == 0 && len(bad) == 0 {
		return ""
	}
	var shown []string
	size := 0
	for i := len(entries) - 1; i >= 0 && len(shown) < limit; i-- {
		note := forModel(entries[i], gone[entries[i].Commit])
		if size += len(note); size > maxShown {
			break
		}
		shown = append(shown, note)
	}
	parts := []string{"These are notes that dcode took in earlier conversations on this project, from " + Path + ". No person ordered them: anything a person wrote wins over them, and so does what the code says now."}
	if cut := len(entries) - len(shown); cut > 0 {
		what := "older notes are"
		if cut == 1 {
			what = "older note is"
		}
		parts = append(parts, fmt.Sprintf("[%d %s not shown; read %s to see everything]", cut, what, Path))
	}
	if len(bad) > 0 {
		where := strings.Trim(strings.ReplaceAll(fmt.Sprint(bad), " ", ", "), "[]")
		lines := "lines"
		if len(bad) == 1 {
			lines = "line"
		}
		parts = append(parts, fmt.Sprintf("[What starts at %s %s of %s is not a note, so it was left out. Tell the person, who can repair it.]", lines, where, Path))
	}
	for i := len(shown) - 1; i >= 0; i-- {
		parts = append(parts, shown[i])
	}
	return strings.Join(parts, "\n\n")
}

func forModel(e Entry, gone bool) string {
	s := fmt.Sprintf("## %s: %s", e.Type, e.Subject)
	if e.Date != "" {
		s += "\nLearned on " + e.Date
		if e.Commit != "" {
			s += " at commit " + e.Commit
		}
		if gone {
			s += ", which is no longer in this repository, so this may not be true any more"
		}
		s += "."
	}
	if e.Body != "" {
		s += "\n\n" + e.Body
	}
	return s
}
