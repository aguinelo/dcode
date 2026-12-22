package tui

import "strings"

// role is what a piece of text means. Color is information, never decoration:
// the screen says the same thing without it.
type role int

const (
	plain  role = iota
	strong      // what the person wrote, and names
	dim         // what qualifies the rest
	accent      // the prompt and the running thing
	good
	bad
)

// codes use weight and the terminal's named colors only. The person's theme
// chose those to be readable on its background, which this program never
// paints and does not know.
var codes = map[role][2]string{
	strong: {"\x1b[1m", "\x1b[22m"},
	dim:    {"\x1b[2m", "\x1b[22m"},
	accent: {"\x1b[36m", "\x1b[39m"},
	good:   {"\x1b[32m", "\x1b[39m"},
	bad:    {"\x1b[31m", "\x1b[39m"},
}

// glyphs are the marks the screen draws, one cell each. States that differ in
// one set differ in the other.
type glyphs struct {
	Prompt, Done, Fail, Folded, More, Ask                 string
	Rule, Bar, TopLeft, TopRight, BottomLeft, BottomRight string
	Spinner                                               []string
}

var unicodeGlyphs = glyphs{
	Prompt: "❯", Done: "✓", Fail: "✗", Folded: "▸", More: "…", Ask: "?",
	Rule: "─", Bar: "│", TopLeft: "╭", TopRight: "╮", BottomLeft: "╰", BottomRight: "╯",
	Spinner: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
}

var asciiGlyphs = glyphs{
	Prompt: ">", Done: "+", Fail: "x", Folded: "*", More: "~", Ask: "?",
	Rule: "-", Bar: "|", TopLeft: ".", TopRight: ".", BottomLeft: "'", BottomRight: "'",
	Spinner: []string{"|", "/", "-", "\\"},
}

// Look is how the screen is drawn on this terminal.
type Look struct {
	Color bool
	ASCII bool
}

// DetectLook reads what the terminal and the person asked for. $DCODE_COLOR
// decides over the rest: it is the person answering for their own terminal.
func DetectLook(getenv func(string) string) Look {
	look := Look{Color: getenv("NO_COLOR") == "" && getenv("TERM") != "dumb", ASCII: getenv("DCODE_ASCII") == "1"}
	switch getenv("DCODE_COLOR") {
	case "always":
		look.Color = true
	case "never":
		look.Color = false
	}
	return look
}

// ActivityVerbs reads whether the activity line says what is being done.
func ActivityVerbs(getenv func(string) string) bool {
	switch strings.ToLower(getenv("DCODE_ACTIVITY_VERBS")) {
	case "0", "false", "off", "no":
		return false
	}
	return true
}

func (l Look) glyphs() glyphs {
	if l.ASCII {
		return asciiGlyphs
	}
	return unicodeGlyphs
}

// paint styles s. It never changes the width of s, and with no color it adds
// nothing at all.
func (l Look) paint(r role, s string) string {
	code, ok := codes[r]
	if !l.Color || !ok || strings.TrimSpace(s) == "" {
		return s
	}
	return code[0] + s + code[1]
}
