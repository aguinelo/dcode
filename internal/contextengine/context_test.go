package contextengine

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/protocol"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func recorded(t *testing.T) []protocol.Event {
	t.Helper()
	data, err := os.ReadFile("testdata/session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return events(t, string(data))
}

func events(t *testing.T, lines string) []protocol.Event {
	t.Helper()
	var all []protocol.Event
	for line := range strings.Lines(lines) {
		var e protocol.Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		all = append(all, e)
	}
	return all
}

func assembled(t *testing.T, log []protocol.Event) []byte {
	t.Helper()
	s, err := Fold(log)
	if err != nil {
		t.Fatal(err)
	}
	messages, err := Assemble(s)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(struct {
		Tools    []ToolDef `json:"tools"`
		Messages []Message `json:"messages"`
	}{s.Tools, messages}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestSameLogSameContext(t *testing.T) {
	const golden = "testdata/context.golden"
	got := assembled(t, recorded(t))
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the context changed:\n%s", got)
	}
	if again := assembled(t, recorded(t)); !bytes.Equal(got, again) {
		t.Error("the same log gave two contexts")
	}
}

// The prompt says the mode the session had when it was made. A later one is told
// with the next thing the person says, once.
func TestAModeIsToldWhenItChanged(t *testing.T) {
	const start = `{"seq":1,"type":"session.created","payload":{"sandbox_mode":"%s"}}
{"seq":2,"type":"session.mode_changed","payload":{"mode":"plan","sandbox_mode":"read-only"}}
{"seq":3,"type":"turn.started","payload":{"text":"one"}}
{"seq":4,"type":"session.context","payload":{"instructions":"x"}}
`
	read := func(lines string) []string {
		s, err := Fold(events(t, lines))
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, m := range s.History {
			said = append(said, m.Text)
		}
		return said
	}
	if got := read(start); got[0] != "one" {
		t.Errorf("told before the prompt: %q", got)
	}
	auto := `{"seq":5,"type":"session.mode_changed","payload":{"mode":"auto","sandbox_mode":"full-access"}}
`
	two := `{"seq":6,"type":"turn.started","payload":{"text":"two"}}
{"seq":7,"type":"turn.started","payload":{"text":"three"}}
`
	if got := read(start + auto + two); !strings.HasPrefix(got[1], "<reminder>") || !strings.HasSuffix(got[1], "\n\ntwo") || got[2] != "three" {
		t.Errorf("read %q", got)
	}
	back := `{"seq":5,"type":"session.mode_changed","payload":{"mode":"plan","sandbox_mode":"read-only"}}
`
	if got := read(start + auto + back + two); got[1] != "two" {
		t.Errorf("a change that came undone was told: %q", got)
	}
}

// What was sent once is sent again unchanged, whatever comes after it. The
// cache and the provider's check of signed reasoning both depend on this.
func TestContextOnlyGrows(t *testing.T) {
	log := recorded(t)
	full, err := Fold(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, upTo := range []int{3, 10, 14, 18, 21} { // where a model call can start
		s, err := Fold(log[:upTo])
		if err != nil {
			t.Fatal(err)
		}
		before, _ := json.Marshal(s.History)
		after, _ := json.Marshal(full.History[:len(s.History)])
		if !bytes.Equal(before, after) {
			t.Errorf("after event %d:\n%s\nbecame:\n%s", upTo, before, after)
		}
	}
}

func TestInterruptedMessageKeepsItsText(t *testing.T) {
	s, err := Fold(events(t, `{"type":"turn.started","payload":{"text":"a"}}
{"type":"message.delta","payload":{"text":"half an ans"}}
{"type":"turn.completed","payload":{"reason":"interrupted"}}
{"type":"turn.started","payload":{"text":"b"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.History) != 3 || s.History[1].Role != RoleAssistant || s.History[1].Text != "half an ans" {
		t.Errorf("history %+v", s.History)
	}
}

func TestFoldRefusesABrokenLog(t *testing.T) {
	for name, log := range map[string]string{
		"payload":              `{"type":"turn.started","payload":3}`,
		"result without call":  `{"type":"tool.completed","payload":{"tool_call_id":"x"}}`,
		"two results":          `{"type":"turn.started","payload":{"text":"a"}}` + "\n" + `{"type":"tool.requested","payload":{"tool_call_id":"x"}}` + "\n" + `{"type":"tool.completed","payload":{"tool_call_id":"x"}}` + "\n" + `{"type":"tool.completed","payload":{"tool_call_id":"x"}}`,
		"check":                `{"type":"done.checked","payload":3}`,
		"two session contexts": `{"type":"session.context","payload":{}}` + "\n" + `{"type":"session.context","payload":{}}`,
	} {
		if s, err := Fold(events(t, log)); err == nil {
			t.Errorf("%s: accepted as %+v", name, s)
		}
	}
}

func TestAssembleRefusesWhatNoModelAccepts(t *testing.T) {
	ask := Message{Role: RoleUser, Text: "a"}
	for name, s := range map[string]Session{
		"no instructions":   {History: []Message{ask}},
		"nothing asked":     {Instructions: "x"},
		"nothing to answer": {Instructions: "x", History: []Message{ask, {Role: RoleAssistant, Text: "b"}}},
	} {
		if got, err := Assemble(s); err == nil {
			t.Errorf("%s: gave %+v", name, got)
		}
	}
}

func TestAssembleDoesNotShareTheHistory(t *testing.T) {
	s := Session{Instructions: "x", History: []Message{{Role: RoleUser, Text: "a"}}}
	got, err := Assemble(s)
	if err != nil {
		t.Fatal(err)
	}
	got[1].Text = "changed"
	if s.History[0].Text != "a" {
		t.Error("changing the result changed the session")
	}
}

func TestAReminderComesAfterTheAnswerItIsAbout(t *testing.T) {
	s, err := Fold(events(t, `{"type":"turn.started","payload":{"text":"a"}}
{"type":"message.delta","payload":{"text":"done"}}
{"type":"message.ended","payload":{}}
{"type":"done.checked","payload":{"unmet":["make check"],"reminder":"it fails"}}
{"type":"message.delta","payload":{"text":"fixed"}}
{"type":"message.ended","payload":{}}
{"type":"done.checked","payload":{"met":["make check"]}}
{"type":"turn.completed","payload":{"reason":"done"}}`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range s.History {
		got = append(got, string(m.Role)+" "+m.Text)
	}
	if want := "user a|assistant done|user it fails|assistant fixed"; strings.Join(got, "|") != want {
		t.Errorf("got %q", got)
	}
}
