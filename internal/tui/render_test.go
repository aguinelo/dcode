package tui

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aguinelo/dcode/internal/protocol"
)

var update = flag.Bool("update", false, "rewrite golden files")

// opened returns a screen that shows a finished conversation.
func opened(t *testing.T, change func(*Options)) *screen {
	t.Helper()
	d := newFakeDaemon()
	d.list = past
	conversation(d, "a")
	s := open(t, d, func(o *Options) {
		o.Start = StartLast
		if change != nil {
			change(o)
		}
	})
	s.shows("O teste falhou.")
	s.until("the list arrives", func() bool { return len(s.m.(*model).list) > 0 })
	s.settle()
	return s
}

func (s *screen) resize(w, h int) { s.send(tea.WindowSizeMsg{Width: w, Height: h}) }

func TestRender_Golden(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		w, h int
		look Look
		do   func(*screen)
	}{
		{"wide", 120, 30, Look{}, nil},
		{"narrow", 80, 24, Look{}, nil},
		{"ascii", 100, 24, Look{ASCII: true}, nil},
		{"color", 120, 30, Look{Color: true}, nil},
		{"choosing", 80, 24, Look{}, func(s *screen) { s.ctrl('r'); s.settle() }},
		{"verdict", 80, 24, Look{}, func(s *screen) { s.typed("/verdict"); s.key(tea.KeyEnter) }},
		{"expanded", 100, 24, Look{}, func(s *screen) { s.key(tea.KeyTab) }},
		{"working", 100, 24, Look{}, func(s *screen) {
			startTurn(s.daemon, "a", "agora conserta")
			call(s.daemon, "a", "c3", "edit", `{"path":"internal/session/store.go"}`)
			s.shows("Editando")
			s.typed("roda com -race")
			s.key(tea.KeyEnter)
		}},
		{"asking", 100, 24, Look{}, func(s *screen) {
			startTurn(s.daemon, "a", "roda os testes")
			call(s.daemon, "a", "c3", "bash", `{"command":"go test -race ./..."}`)
			ask(s.daemon, "a", "q1", "go test -race ./...")
			s.shows("Esperando")
		}},
		{"mode", 72, 20, Look{Color: true}, func(s *screen) { s.inMode("auto", "full-access") }},
		{"help", 100, 24, Look{}, func(s *screen) { s.typed("?") }},
		{"menu", 80, 24, Look{}, func(s *screen) { s.typed("/"); s.key(tea.KeyDown) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := opened(t, func(o *Options) { o.Look = tt.look })
			s.resize(tt.w, tt.h)
			if tt.do != nil {
				tt.do(s)
			}
			got := s.raw() + "\n"
			path := filepath.Join("testdata", tt.name+".golden")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// Whatever the size and content, the frame is exactly the terminal.
func TestRender_FitsEveryTerminal(t *testing.T) {
	t.Parallel()
	for _, lang := range []string{"pt-BR", "en"} {
		for _, look := range []Look{{Color: true}, {ASCII: true}} {
			t.Run(fmt.Sprintf("%s %+v", lang, look), func(t *testing.T) {
				t.Parallel()
				s := opened(t, func(o *Options) { o.Lang, o.Look = lang, look })
				startTurn(s.daemon, "a", "日本語の長い文章を折り返す必要があります "+strings.Repeat("palavra ", 40)+strings.Repeat("x", 300))
				call(s.daemon, "a", "c3", "grep", `{"pattern":"`+strings.Repeat("çã日", 60)+`"}`)
				s.until("the turn runs", func() bool { return s.m.(*model).talk.running })
				for i := range 14 {
					s.typed(fmt.Sprint("linha ", i))
					s.ctrl('j')
				}
				s.settle()
				for _, mode := range []string{"", "help", "choosing", "queued"} {
					switch mode {
					case "choosing":
						s.ctrl('r')
					case "queued":
						s.key(tea.KeyEscape)
						for range 5 {
							s.typed("fila")
							s.key(tea.KeyEnter)
						}
					case "help":
						s.m.(*model).help = true
					}
					for w := 1; w <= 200; w += 1 + w/12 {
						for _, h := range []int{1, 2, 5, 8, 12, 24, 60} {
							s.resize(w, h)
							lines := strings.Split(s.raw(), "\n")
							if len(lines) != h {
								t.Fatalf("%s %+v %s %dx%d: %d lines", lang, look, mode, w, h, len(lines))
							}
							for i, line := range lines {
								if got := ansi.StringWidth(line); got > w {
									t.Fatalf("%s %+v %s %dx%d: line %d is %d wide: %q", lang, look, mode, w, h, i, got, ansi.Strip(line))
								}
							}
							if c := s.m.View().Cursor; c != nil && (c.X < 0 || c.X >= w || c.Y < 0 || c.Y >= h) {
								t.Fatalf("%dx%d: cursor at %d,%d", w, h, c.X, c.Y)
							}
						}
					}
					s.m.(*model).help = false
				}
			})
		}
	}
}

func TestRender_ColorChangesNothingButColor(t *testing.T) {
	t.Parallel()
	color := opened(t, func(o *Options) { o.Look.Color = true })
	mono := opened(t, nil)
	if color.text() != mono.raw() {
		t.Errorf("with color:\n%s\nwithout:\n%s", color.text(), mono.raw())
	}
	if strings.Contains(mono.raw(), "\x1b") {
		t.Error("the monochrome screen has escapes")
	}
	for _, banned := range []string{"38;", "48;"} {
		if strings.Contains(color.raw(), "\x1b["+banned) {
			t.Errorf("the screen chooses a fixed color: %q", banned)
		}
	}
}

func TestRender_ASCIIDrawsNothingElse(t *testing.T) {
	t.Parallel()
	for _, lang := range []string{"pt-BR", "en"} {
		d := newFakeDaemon()
		s := open(t, d, func(o *Options) { o.Look.ASCII, o.Lang = true, lang })
		s.shows("test-model")
		check := func(what string) {
			t.Helper()
			for _, r := range s.text() {
				if r > 127 {
					t.Fatalf("%s, %s: %q on screen:\n%s", lang, what, r, s.text())
				}
			}
		}
		check("welcome")
		s.typed("?")
		check("help")
		s.typed("x")
		startTurn(d, "new", "go")
		call(d, "new", "c", "read", `{"path":"x"}`)
		s.until("the call runs", func() bool { return s.m.(*model).talk.current() != nil })
		check("running")
		result(d, "new", "c", false, "bad")
		endTurn(d, "new", protocol.ReasonInterrupted)
		s.until("the turn ends", func() bool { return !s.m.(*model).talk.running })
		check("after")
	}
}

func TestRender_ToolStatesDifferWithoutColor(t *testing.T) {
	t.Parallel()
	for _, g := range []glyphs{unicodeGlyphs, asciiGlyphs} {
		seen := map[string]bool{g.Done: true, g.Fail: true}
		for _, frame := range g.Spinner {
			seen[frame] = true
		}
		if len(seen) != 2+len(g.Spinner) {
			t.Errorf("two states share a mark: %v", g)
		}
	}
}

func TestRender_AFinishedTurnFoldsItsActions(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	s.shows("❯ conserta o teste")
	s.shows("▸ 2 ações em 0,0 s")
	s.lacks("Vou ler o arquivo.")
	s.lacks("store.go")
	s.shows("Rodar     go test ./...") // nothing after it fixed this failure
	s.shows("FAIL store_test.go:12")
	s.key(tea.KeyTab)
	s.shows("Vou ler o arquivo.")
	s.shows("Ler       internal/session/store.go")
	s.shows("dois")
	s.key(tea.KeyTab)
	s.lacks("dois")
}

func TestRender_AFailureThatWasFixedFoldsToo(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	call(d, "new", "c1", "bash", `{"command":"go test"}`)
	result(d, "new", "c1", false, "it broke")
	s.shows("it broke")
	call(d, "new", "c2", "bash", `{"command":"go test"}`)
	result(d, "new", "c2", true, "ok")
	d.emit("new", protocol.EventMessageDelta, protocol.MessageDelta{Text: "Pronto."})
	endTurn(d, "new", protocol.ReasonDone)
	s.shows("▸ 2 ações")
	s.lacks("it broke")
}

func TestRender_AnInterruptedTurnStaysOpen(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	call(d, "new", "c1", "read", `{"path":"a.go"}`)
	result(d, "new", "c1", true, "one\ntwo")
	endTurn(d, "new", protocol.ReasonInterrupted)
	s.shows("turno interrompido")
	s.shows("Ler       a.go")
	s.shows("2 linhas")
	s.lacks("▸")
}

func TestRender_LongFailureIsCutUntilOpened(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	call(d, "new", "c", "bash", `{"command":"make"}`)
	var out strings.Builder
	for i := range 40 {
		fmt.Fprintf(&out, "erro %d\n", i)
	}
	result(d, "new", "c", false, out.String())
	s.shows("mais 30 linhas, Tab abre")
	s.key(tea.KeyTab)
	s.shows("erro 39")
}

func TestRender_RunningCallSaysWhatItDoes(t *testing.T) {
	t.Parallel()
	now := clock
	d := newFakeDaemon()
	s := open(t, d, func(o *Options) { o.Now = func() time.Time { return now } })
	startTurn(d, "new", "x")
	call(d, "new", "c", "read", `{"path":"README.md"}`)
	s.shows("Lendo README.md")
	now = clock.Add(12400 * time.Millisecond)
	s.shows("12,4 s")
	now = clock.Add(75 * time.Second)
	s.shows("1 min 15 s")
	call(d, "new", "c2", "fetch", `{}`) // a tool this client has no word for
	s.shows("fetch")
}

func TestRender_PathsKeepTheEndAndCommandsTheStart(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	call(d, "new", "c1", "read", `{"path":"start/`+strings.Repeat("deep/", 40)+`end.go"}`)
	call(d, "new", "c2", "bash", `{"command":"first `+strings.Repeat("word ", 40)+`last"}`)
	s.shows("end.go")
	s.shows("Rodar     first word")
	for _, line := range s.lines() {
		if strings.Contains(line, "start/") {
			t.Errorf("unexpected line %q", line)
		}
	}
}

func TestRender_OutputCannotDriveTheTerminal(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	d.emit("new", protocol.EventMessageDelta, protocol.MessageDelta{Text: "a\x1b[2Jb\x07c\rd\x1b]0;title\x07e"})
	call(d, "new", "c", "bash", `{"command":"echo \u001b[31mhi\nthere"}`)
	result(d, "new", "c", false, "\x1b[5mblink\x1b[0m\ttab\u009b31m")
	s.shows("abcde")
	s.shows("echo hi there")
	s.shows("blink    tab")
	if raw := s.raw(); strings.ContainsAny(raw, "\x1b\x07\r\u009b") {
		t.Errorf("control characters reached the screen: %q", raw)
	}
}

func TestRender_FailuresOfTheSessionAreVisible(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	d.emit("new", protocol.EventSessionError, protocol.Error{Code: "internal", Message: "the model is on fire"})
	endTurn(d, "new", protocol.ReasonError)
	s.shows("✗ the model is on fire")
	for reason, want := range map[string]string{
		protocol.ReasonDaemonRestart: "o daemon parou no meio deste turno",
		protocol.ReasonRefused:       "o modelo recusou responder",
		"novelty":                    "novelty",
	} {
		startTurn(d, "new", "x")
		endTurn(d, "new", reason)
		s.shows(want)
	}
	d.emit("new", protocol.EventTurnStarted, 42)
	s.shows("cannot read event")
	result(d, "new", "nobody", true, "")
	s.shows(`no call "nobody"`)
}

func TestRender_ScriptedSessionSaysSo(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	s.shows("test-model")
	d.emit("new", protocol.EventSessionCreated, protocol.Session{ID: "new", Model: protocol.ScriptedModel})
	s.shows("roteiro fixo, não é um modelo")
	for _, w := range []int{200, 100, 60, 40} {
		s.resize(w, 24)
		if last := s.lines()[23]; !strings.Contains(last, "roteiro fixo, não é um modelo") {
			t.Errorf("at %d columns the footer is %q", w, last)
		}
	}
	s.ctrl('r')
	s.shows("roteiro fixo, não é um modelo")
	startTurn(d, "new", "x")
	s.shows("^C interrompe")
	s.shows("roteiro fixo, não é um modelo")
}

func TestRender_LongListKeepsTheCursorVisible(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	var many []protocol.Conversation
	for i := range 40 {
		many = append(many, protocol.Conversation{ID: fmt.Sprint("s", i), Title: fmt.Sprint("conversa ", i), Turns: 2, LastActivity: clock.Add(-time.Duration(i) * 24 * time.Hour)})
	}
	s.daemon.mu.Lock()
	s.daemon.list = many
	s.daemon.mu.Unlock()
	s.ctrl('r')
	s.shows("conversa 0")
	s.shows("↓ mais ")
	for range 39 {
		s.key(tea.KeyDown)
	}
	s.shows("❯ conversa 39")
	s.shows("39 dias")
}

func TestRender_WindowTitleAndAltScreen(t *testing.T) {
	t.Parallel()
	s := opened(t, nil)
	v := s.m.View()
	if !v.AltScreen || v.WindowTitle != "dcode · conserta o teste" || v.Cursor == nil {
		t.Errorf("view = alt %v, title %q, cursor %v", v.AltScreen, v.WindowTitle, v.Cursor)
	}
	s.ctrl('r')
	s.typed("con")
	line, c := "", s.m.View().Cursor
	if c != nil {
		line = s.lines()[c.Y]
	}
	if !strings.HasSuffix(ansi.Truncate(line, c.X, ""), "filtrar con") {
		t.Errorf("the cursor is not at the end of the filter: %v in %q", c, line)
	}
}

func TestLanguage(t *testing.T) {
	t.Parallel()
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	for _, tt := range []struct {
		env  func(string) string
		want string
	}{
		{env(), "pt-BR"},
		{env("LANG", "en_US.UTF-8"), "en"},
		{env("LANG", "de_DE.UTF-8"), "pt-BR"},
		{env("LANG", "en_US.UTF-8", "LC_ALL", "pt_BR.UTF-8"), "pt-BR"},
		{env("LC_ALL", "pt_BR.UTF-8", "DCODE_LANG", "en"), "en"},
	} {
		if got := Language(tt.env); got != tt.want {
			t.Errorf("Language = %s, want %s", got, tt.want)
		}
	}
	for lang := range languages {
		v := reflect.ValueOf(words(lang, false))
		for i := range v.NumField() {
			if v.Field(i).String() == "" {
				t.Errorf("%s has no text for %s", lang, v.Type().Field(i).Name)
			}
		}
	}
}

func TestDetectLook(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		vars map[string]string
		want Look
	}{
		{nil, Look{Color: true}},
		{map[string]string{"NO_COLOR": "1"}, Look{}},
		{map[string]string{"TERM": "dumb"}, Look{}},
		{map[string]string{"NO_COLOR": "1", "DCODE_COLOR": "always"}, Look{Color: true}},
		{map[string]string{"DCODE_COLOR": "never", "DCODE_ASCII": "1"}, Look{ASCII: true}},
	} {
		if got := DetectLook(func(k string) string { return tt.vars[k] }); got != tt.want {
			t.Errorf("%v: %+v, want %+v", tt.vars, got, tt.want)
		}
	}
}

func TestRender_ActivityWithoutVerbs(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]bool{"": true, "1": true, "0": false, "false": false, "OFF": false, "no": false} {
		if got := ActivityVerbs(func(string) string { return value }); got != want {
			t.Errorf("DCODE_ACTIVITY_VERBS=%q gives %v", value, got)
		}
	}
	d := newFakeDaemon()
	s := open(t, d, func(o *Options) { o.NoVerbs = true })
	startTurn(d, "new", "x")
	s.shows("^C interrompe")
	s.lacks("Trabalhando")
	call(d, "new", "c1", "read", `{"path":"README.md"}`)
	s.shows("Ler       README.md") // the action itself still says what it is
	s.lacks("Lendo")
}

func TestRender_ANoteShowsWhatItSays(t *testing.T) {
	t.Parallel()
	d := newFakeDaemon()
	s := open(t, d, nil)
	startTurn(d, "new", "x")
	call(d, "new", "c1", "remember", `{"type":"gotcha","subject":"generate first","body":"Run go generate."}`)
	s.shows("Anotar    generate first")
}

// Several terminals look alike, and a request in the wrong project is work in
// the wrong project.
func TestFooter_NamesTheFolder(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		folder string
		width  int
		want   string
		not    string
	}{
		{"/work/projects/dcode", 100, "dcode   test-model", "work"},
		{"/work/projects/dcode", 30, "dcode   test-model", "Tab"},
		{"/work/projects/dcode", 14, "test-model", "dcode"},
		{"/work/a-name-that-is-far-too-long-to-show", 100, "a-name-that-is-far-too-…   test-model", "long"},
		{"/work/\x1b[31mred\nline", 100, "red line   test-model", "\x1b"},
		{"/", 100, "/   test-model", ""},
	} {
		m := newModel(t.Context(), Options{Workspace: c.folder, Lang: "pt-BR"})
		m.width, m.talk.session.Model = c.width, "test-model"
		got := m.footer()
		if bare := ansi.Strip(got); !strings.HasSuffix(bare, c.want) || c.not != "" && strings.Contains(got, c.not) && c.not != "\x1b" ||
			strings.Contains(got, "\x1b[31m") || ansi.StringWidth(got) > c.width {
			t.Errorf("%q in %d columns: %q", c.folder, c.width, got)
		}
	}
}
