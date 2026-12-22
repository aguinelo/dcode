package provider

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/contextengine"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func call(id, input string) contextengine.ToolCall {
	return contextengine.ToolCall{ID: id, Name: "read", Input: json.RawMessage(input)}
}

func result(id, output string, failed bool) contextengine.Message {
	return contextengine.Message{Role: contextengine.RoleTool, ToolResult: &contextengine.ToolResult{ToolCallID: id, Output: output, IsError: failed}}
}

func conversation() Request {
	return Request{
		Model: "claude-opus-5-6",
		Tools: []contextengine.ToolDef{
			{Name: "read", Description: "Read.", Schema: json.RawMessage(`{"type":"object"}`)},
			{Name: "bash", Description: "Run.", Schema: json.RawMessage(`{"type":"object"}`)},
		},
		Messages: []contextengine.Message{
			{Role: contextengine.RoleSystem, Text: "You are dcode."},
			{Role: contextengine.RoleUser, Text: "fix a && b"},
			{Role: contextengine.RoleAssistant, Text: "On it.", ToolCalls: []contextengine.ToolCall{call("c1", `{"path":"a"}`), call("c2", `{"path":"b"}`)},
				Raw: json.RawMessage(`[{"type":"thinking","thinking":"","signature":"s1"},{"type":"text","text":"On it."},{"type":"tool_use","id":"c1","name":"read","input":{"path":"a"}},{"type":"tool_use","id":"c2","name":"read","input":{"path":"b"}}]`)},
			result("c1", "1\ta", false),
			result("c2", "there is no file b", true),
			{Role: contextengine.RoleAssistant, Text: " \n", ToolCalls: []contextengine.ToolCall{call("c3", `{"path":"c"}`)}},
			result("c3", "", false),
			{Role: contextengine.RoleUser, Text: "and now?"},
		},
	}
}

func TestClaudeEncode(t *testing.T) {
	wire, err := Claude{}.Encode(conversation())
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := json.Indent(&got, wire.Body, "", "  "); err != nil {
		t.Fatal(err)
	}
	got.WriteByte('\n')
	const golden = "testdata/request.golden"
	if *update {
		if err := os.WriteFile(golden, got.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("the request changed:\n%s", got.String())
	}
}

func TestClaudeEncodeByModel(t *testing.T) {
	for _, c := range []struct {
		model    string
		most     int
		thinking bool
	}{
		{"claude-opus-5-6", 128000, true},
		{"claude-sonnet-4-6", 128000, true},
		{"claude-haiku-4-5-20251001", 64000, false},
		{"claude-opus-4-5", 64000, false},
		{"claude-sonnet-4", 64000, false},
		{"claude-opus-4-1", 32000, false},
		{"claude-opus-4", 32000, false},
		{"claude-new-9", 32000, true},
	} {
		req := conversation()
		req.Model = c.model
		wire, err := Claude{}.Encode(req)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			MaxTokens int             `json:"max_tokens"`
			Thinking  json.RawMessage `json:"thinking"`
			Output    json.RawMessage `json:"output_config"`
		}
		if err := json.Unmarshal(wire.Body, &got); err != nil {
			t.Fatal(err)
		}
		if got.MaxTokens != c.most || (got.Thinking != nil) != c.thinking || (got.Output != nil) != c.thinking {
			t.Errorf("%s: %+v", c.model, got)
		}
	}
}

func TestClaudeRefusesAConversationTheAPIWould(t *testing.T) {
	ask := contextengine.Message{Role: contextengine.RoleUser, Text: "a"}
	asked := contextengine.Message{Role: contextengine.RoleAssistant, ToolCalls: []contextengine.ToolCall{call("c1", `{}`)}}
	for name, messages := range map[string][]contextengine.Message{
		"result without a call": {ask, result("c1", "", false)},
		"call without a result": {ask, asked, ask},
		"two results":           {ask, asked, result("c1", "", false), result("c1", "", false)},
		"call at the end":       {ask, asked},
		"unknown role":          {{Role: "other", Text: "a"}},
	} {
		if wire, err := (Claude{}).Encode(Request{Model: "claude-opus-5-6", Messages: messages}); err == nil {
			t.Errorf("%s: sent %s", name, wire.Body)
		}
	}
}

// decode feeds the frames of a stream to a new decoder.
func decode(t *testing.T, frames string) []StreamEvent {
	t.Helper()
	d := Claude{}.NewDecoder()
	var all []StreamEvent
	for line := range strings.Lines(frames) {
		if line = strings.TrimSpace(line); line != "" {
			events, err := d.Decode(WireEvent{Data: []byte(line)})
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, events...)
		}
	}
	return append(all, d.Close()...)
}

const opening = `{"type":"message_start","message":{"usage":{"input_tokens":10,"output_tokens":1,"cache_read_input_tokens":7,"cache_creation_input_tokens":3}}}
{"type":"ping"}
{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}
{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":""}}
{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig"}}
{"type":"content_block_stop","index":0}
{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}
{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hel"}}
{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"lo"}}
{"type":"content_block_stop","index":1}
`

const oneCall = `{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"c1","name":"read","input":{}}}
{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":""}}
{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"path\":"}}
{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"a\"}"}}
{"type":"content_block_stop","index":2}
`

func ending(reason string) string {
	return `{"type":"message_delta","delta":{"stop_reason":"` + reason + `"},"usage":{"output_tokens":42}}
{"type":"message_stop"}
`
}

func TestClaudeDecodesTextAndCalls(t *testing.T) {
	got := decode(t, opening+oneCall+`{"type":"something_new"}`+"\n"+ending("tool_use"))
	read := call("c1", `{"path":"a"}`)
	want := []StreamEvent{
		{Type: EventTextDelta, Text: "Hel"},
		{Type: EventTextDelta, Text: "lo"},
		{Type: EventToolCall, ToolCall: &read},
		{Type: EventDone, Usage: &Usage{InputTokens: 10, OutputTokens: 42, CacheReadTokens: 7, CacheWriteTokens: 3},
			Raw: json.RawMessage(`[{"signature":"sig","thinking":"","type":"thinking"},{"text":"Hello","type":"text"},{"id":"c1","input":{"path":"a"},"name":"read","type":"tool_use"}]`)},
	}
	if !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		t.Errorf("got  %s\nwant %s", a, b)
	}
}

func TestClaudeKeepsRedactedThinkingAndDropsEmptyText(t *testing.T) {
	got := decode(t, `{"type":"content_block_start","index":0,"content_block":{"type":"redacted_thinking","data":"xyz"}}
{"type":"content_block_stop","index":0}
{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}
{"type":"content_block_stop","index":1}
{"type":"content_block_start","index":2,"content_block":{"type":"text","text":" \n\n"}}
{"type":"content_block_stop","index":2}
`+ending("end_turn"))
	got = slices.DeleteFunc(got, func(e StreamEvent) bool { return e.Type == EventTextDelta })
	if len(got) != 1 || string(got[0].Raw) != `[{"data":"xyz","type":"redacted_thinking"}]` {
		t.Errorf("got %+v", got)
	}
}

// Thinking is tied to everything before it, so nothing before it may go.
func TestClaudeKeepsBlankTextThatThinkingFollows(t *testing.T) {
	got := decode(t, `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"\n"}}
{"type":"content_block_stop","index":0}
{"type":"content_block_start","index":1,"content_block":{"type":"redacted_thinking","data":"xyz"}}
{"type":"content_block_stop","index":1}
`+ending("end_turn"))
	if raw := string(got[len(got)-1].Raw); raw != `[{"text":"\n","type":"text"},{"data":"xyz","type":"redacted_thinking"}]` {
		t.Errorf("got %s", raw)
	}
}

// The model gets its own broken input back, and the tool's error with it.
func TestClaudeWrapsInputThatIsNotJSON(t *testing.T) {
	for _, partial := range []string{`{\"path\":`, `[1]`} {
		got := decode(t, `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"c1","name":"read","input":{}}}
{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"`+partial+`"}}
{"type":"content_block_stop","index":0}
`+ending("tool_use"))
		if len(got) != 2 || got[0].Type != EventToolCall {
			t.Fatalf("got %+v", got)
		}
		var input map[string]string
		if err := json.Unmarshal(got[0].ToolCall.Input, &input); err != nil || input["INVALID_JSON"] == "" {
			t.Errorf("input %s", got[0].ToolCall.Input)
		}
		if !strings.Contains(string(got[1].Raw), "INVALID_JSON") {
			t.Errorf("raw %s", got[1].Raw)
		}
	}
}

func TestClaudeCallWithoutInput(t *testing.T) {
	got := decode(t, `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"c1","name":"read","input":{}}}
{"type":"content_block_stop","index":0}
`+ending("tool_use"))
	if len(got) != 2 || string(got[0].ToolCall.Input) != "{}" {
		t.Errorf("got %+v", got)
	}
}

func TestClaudeDropsTheCallsOfACutAnswer(t *testing.T) {
	for _, reason := range []string{"max_tokens", "model_context_window_exceeded"} {
		got := decode(t, opening+oneCall+ending(reason))
		last := got[len(got)-1]
		if len(got) != 3 || last.Type != EventDone || !last.Truncated || last.Raw != nil {
			t.Errorf("%s: %+v", reason, got)
		}
	}
}

func TestClaudeEndingsThatAreErrors(t *testing.T) {
	refusal := `{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"category":"cyber","explanation":"Not this."}},"usage":{"output_tokens":42}}
{"type":"message_stop"}`
	for _, c := range []struct {
		name, frames string
		class        ErrorClass
		retry        bool
		says         string
	}{
		{"refusal", opening + oneCall + refusal, ErrClassRefused, false, "cyber"},
		{"refusal without details", opening + ending("refusal"), ErrClassRefused, false, "declined"},
		{"cut connection", opening, ErrClassTransport, true, "ended"},
		{"unmatched schema", opening + ending("schema_enforcement_failed"), ErrClassProvider, true, "schema"},
		{"new reason", opening + ending("sideways"), ErrClassProvider, false, "sideways"},
		{"overloaded", `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`, ErrClassProvider, true, "Overloaded"},
		{"rate", `{"type":"error","error":{"type":"rate_limit_error","message":"slow"}}`, ErrClassRateLimit, true, "slow"},
		{"credential", `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`, ErrClassAuth, false, "bad key"},
		{"billing", `{"type":"error","error":{"type":"billing_error","message":"no credit"}}`, ErrClassQuota, false, "no credit"},
		{"too long", `{"type":"error","error":{"type":"invalid_request_error","message":"prompt is too long: 9"}}`, ErrClassContextSize, false, "too long"},
		{"our fault", `{"type":"error","error":{"type":"invalid_request_error","message":"bad field"}}`, ErrClassBadRequest, false, "bad field"},
		{"unknown", `{"type":"error","error":{"type":"odd_error","message":"huh"}}`, ErrClassProvider, true, "odd_error"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := decode(t, c.frames)
			ends := 0
			for _, e := range got {
				if e.Type == EventDone || e.Type == EventError {
					ends++
				}
				if e.Type == EventToolCall {
					t.Error("a call was released")
				}
			}
			last := got[len(got)-1]
			if ends != 1 || last.Type != EventError {
				t.Fatalf("got %+v", got)
			}
			if last.Err.Class != c.class || last.Err.Retryable != c.retry || !strings.Contains(last.Err.Message, c.says) {
				t.Errorf("got %+v", last.Err)
			}
			if c.class == ErrClassRefused && (last.Usage == nil || last.Usage.OutputTokens != 42) {
				t.Errorf("a refusal is paid for: %+v", last.Usage)
			}
			// The count of the start is not the count of the end.
			if !strings.Contains(c.frames, `"message_delta"`) && last.Usage != nil {
				t.Errorf("the count was not complete: %+v", last.Usage)
			}
		})
	}
}

func TestClaudeCannotReadAFrame(t *testing.T) {
	for _, frame := range []string{`{`, `{"type":"content_block_delta","index":4,"delta":{"type":"text_delta","text":"x"}}`} {
		if got, err := (Claude{}).NewDecoder().Decode(WireEvent{Data: []byte(frame)}); err == nil {
			t.Errorf("%s: %+v", frame, got)
		}
	}
}

func TestFamilyFor(t *testing.T) {
	f, err := FamilyFor("claude-opus-5-6")
	if err != nil || f.Name() != "claude" || f.DefaultLimits().MaxIterations != 50 {
		t.Errorf("got %v, %v", f, err)
	}
	for _, model := range []string{"", "gpt-9", "scripted"} {
		if _, err := FamilyFor(model); err == nil || !strings.Contains(err.Error(), "claude-") {
			t.Errorf("%q: %v", model, err)
		}
	}
}
