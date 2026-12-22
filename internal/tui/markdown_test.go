package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/aguinelo/dcode/internal/protocol"
)

func prose(t *testing.T, look Look, text string, width int) []string {
	t.Helper()
	m := newModel(t.Context(), Options{Lang: "pt-BR", Look: look})
	return m.prose(text, width)
}

func TestProse_ReadsMarkdown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"bold", "- **Usar git:** ver `git log`.", []string{"- Usar git: ver git log."}},
		{"code holds its stars", "veja `a ** b ** c` e ``x`y``", []string{"veja a ** b ** c e x`y"}},
		{"code in bold", "**rode `go test`** já", []string{"rode go test já"}},
		{"no pair", "um **aberto e `outro", []string{"um **aberto e `outro"}},
		{"a list keeps its mark", "* um\n* dois", []string{"* um", "* dois"}},
		{"paths and sums", "src/**/*.go e test/**/*.go, 2**3 e 4**5", []string{"src/**/*.go e test/**/*.go, 2**3 e 4**5"}},
		{"nothing inside", "**** e `` fim", []string{"**** e `` fim"}},
		{"heading", "## Como `usar`\ntexto\n#hashtag", []string{"Como usar", "texto", "#hashtag"}},
		{"block", "rode:\n```sh\n# um **dois**\n\n\n\n  go test ./...\n```\nfim",
			[]string{"rode:", "│ # um **dois**", "│", "│", "│", "│   go test ./...", "fim"}},
		{"block in a list", "1. rode\n   ```\n   a\n     b\n   ```", []string{"1. rode", "│ a", "│   b"}},
		{"block still arriving", "```go\nx := 1", []string{"│ x := 1"}},
		{"fence inside a longer one", "````\n```\n````\nfim", []string{"│ ```", "fim"}},
		{"blank lines", "a\n\n\n\nb\n\n", []string{"a", "", "b"}},
		{"nothing", "\n \n", nil},
	} {
		if got := prose(t, Look{}, c.text, 60); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestProse_Styles(t *testing.T) {
	t.Parallel()
	got := prose(t, Look{Color: true}, "a **b `c` d** `e`\n# t", 60)
	want := []string{"a \x1b[1mb \x1b[22m\x1b[36mc\x1b[39m\x1b[1m d\x1b[22m \x1b[36me\x1b[39m", "\x1b[1mt\x1b[22m"}
	if !slices.Equal(got, want) {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}

// What is styled has to fit too, and no style may run into the next line.
func TestProse_FitsAnyWidth(t *testing.T) {
	t.Parallel()
	text := "Isto é **um trecho longo em negrito com `código dentro` e ação** fim.\n- `internal/tui/markdown.go` 日本語 **日本語**\n```\ngo test -race ./internal/... -run TestProse\n```"
	letters := func(s string) string {
		return strings.NewReplacer(" ", "", "\n", "", "│", "", "…", "").Replace(s)
	}
	want := letters(strings.NewReplacer("`", "", "**", "").Replace(text))
	for width := 4; width <= 100; width++ {
		lines := prose(t, Look{Color: true}, text, width)
		for _, line := range lines {
			if w := ansi.StringWidth(line); w > width {
				t.Fatalf("width %d: %q takes %d", width, line, w)
			}
			for on, off := range map[string]string{"\x1b[1m": "\x1b[22m", "\x1b[36m": "\x1b[39m"} {
				if strings.LastIndex(line, on) > strings.LastIndex(line, off) {
					t.Fatalf("width %d: %q leaves a style on", width, line)
				}
			}
		}
		if got := letters(ansi.Strip(strings.Join(lines, "\n"))); got != want {
			t.Fatalf("width %d lost text:\n got %q\nwant %q", width, got, want)
		}
	}
	if got := prose(t, Look{}, "```\nabcdefgh\n```", 8); !slices.Equal(got, []string{"│ abcdef", "… gh"}) {
		t.Errorf("a long command: %q", got)
	}
}

func TestProse_OnTheScreen(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	startTurn(s.daemon, "a", "e **eu**?")
	s.daemon.emit("a", protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t", Text: "- **Doc"})
	s.shows("- **Doc")
	s.daemon.emit("a", protocol.EventMessageDelta, protocol.MessageDelta{TurnID: "t", Text: "umentar:** README"})
	s.shows("- Documentar: README")
	s.shows("❯ e **eu**?") // what the person wrote stays as written
}
