package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aguinelo/dcode/internal/contextengine"
)

// Claude is the family of Anthropic's models.
type Claude struct{}

func (Claude) Name() string          { return "claude" }
func (Claude) Models() []string      { return []string{"claude-"} }
func (Claude) DefaultLimits() Limits { return Limits{MaxIterations: 50} }

// claudeOutput is the most tokens a model accepts to answer with. An older
// model also takes no adaptive thinking and no effort.
var claudeOutput = []struct {
	prefix string
	most   int
	older  bool
}{
	{"claude-fable-5", 128000, false},
	{"claude-mythos-5", 128000, false},
	{"claude-opus-5", 128000, false},
	{"claude-sonnet-5", 128000, false},
	{"claude-haiku-5", 128000, false},
	{"claude-opus-4-8", 128000, false},
	{"claude-opus-4-7", 128000, false},
	{"claude-opus-4-6", 128000, false},
	{"claude-sonnet-4-6", 128000, false},
	{"claude-haiku-4-5", 64000, true},
	{"claude-sonnet-4-5", 64000, true},
	{"claude-opus-4-5", 64000, true},
	{"claude-sonnet-4-0", 64000, true},
	{"claude-sonnet-4-2025", 64000, true},
	{"claude-opus-4-1", 32000, true},
	{"claude-opus-4-0", 32000, true},
	{"claude-opus-4-2025", 32000, true},
}

// claudeCeiling returns the output limit of a model. One that the table does
// not know is taken as new, with the lowest limit.
func claudeCeiling(model string) (most int, older bool) {
	switch model { // aliases that are also the start of other names
	case "claude-sonnet-4":
		return 64000, true
	case "claude-opus-4":
		return 32000, true
	}
	for _, m := range claudeOutput {
		if strings.HasPrefix(model, m.prefix) {
			return m.most, m.older
		}
	}
	return 32000, false
}

type claudeRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	Stream    bool            `json:"stream"`
	Thinking  *claudeThinking `json:"thinking,omitempty"`
	Output    *claudeEffort   `json:"output_config,omitempty"`
	Tools     []claudeTool    `json:"tools,omitempty"`
	System    []block         `json:"system,omitempty"`
	Messages  []claudeMessage `json:"messages"`
}

type claudeThinking struct {
	Type string `json:"type"`
}

type claudeEffort struct {
	Effort string `json:"effort"`
}

type claudeTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"input_schema"`
	Eager       bool            `json:"eager_input_streaming,omitempty"`
	Cache       *cacheMark      `json:"cache_control,omitempty"`
}

type cacheMark struct {
	Type string `json:"type"`
}

type claudeMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"` // []block, or the provider's own json.RawMessage
}

// block is a content block. As a map it keeps the fields it does not know,
// and they have to go back as they came.
type block map[string]any

// Encode writes the body of a Messages API request. It asks for the cache at
// the three places where the prefix can end next time: after the tools, after
// the instructions and after the last message.
func (Claude) Encode(req Request) (WireRequest, error) {
	most, older := claudeCeiling(req.Model)
	body := claudeRequest{Model: req.Model, MaxTokens: most, Stream: true}
	if !older {
		body.Thinking, body.Output = &claudeThinking{"adaptive"}, &claudeEffort{"medium"}
	}
	for _, t := range req.Tools {
		body.Tools = append(body.Tools, claudeTool{Name: t.Name, Description: t.Description, Schema: t.Schema, Eager: !older})
	}
	mark := &cacheMark{"ephemeral"}
	if n := len(body.Tools); n > 0 {
		body.Tools[n-1].Cache = mark
	}

	// The user's side of the exchange, results included, is one message.
	var user []block
	flush := func() {
		if user != nil {
			body.Messages = append(body.Messages, claudeMessage{"user", user})
			user = nil
		}
	}
	open := map[string]bool{} // the calls with no result yet
	for i, m := range req.Messages {
		if m.Role != contextengine.RoleTool && len(open) > 0 {
			return WireRequest{}, fmt.Errorf("message %d comes before the results of %d calls", i, len(open))
		}
		switch m.Role {
		case contextengine.RoleSystem:
			body.System = append(body.System, block{"type": "text", "text": m.Text})
		case contextengine.RoleUser:
			user = append(user, block{"type": "text", "text": m.Text})
		case contextengine.RoleTool:
			r := m.ToolResult
			if r == nil || !open[r.ToolCallID] {
				return WireRequest{}, fmt.Errorf("message %d is a result of no open call", i)
			}
			delete(open, r.ToolCallID)
			b := block{"type": "tool_result", "tool_use_id": r.ToolCallID, "content": r.Output}
			if r.IsError {
				b["is_error"] = true
			}
			user = append(user, b)
		case contextengine.RoleAssistant:
			flush()
			for _, c := range m.ToolCalls {
				open[c.ID] = true
			}
			if content := claudeAnswer(m); content != nil {
				body.Messages = append(body.Messages, claudeMessage{"assistant", content})
			}
		default:
			return WireRequest{}, fmt.Errorf("message %d has the unknown role %q", i, m.Role)
		}
	}
	if len(user) == 0 || len(open) > 0 {
		return WireRequest{}, errors.New("there is nothing for the model to answer")
	}
	user[len(user)-1]["cache_control"] = mark
	flush()
	if n := len(body.System); n > 0 {
		body.System[n-1]["cache_control"] = mark
	}
	data, err := json.Marshal(body)
	return WireRequest{Body: data}, err
}

// claudeAnswer is a message of the model, as it came whenever that is known.
func claudeAnswer(m contextengine.Message) any {
	if m.Raw != nil {
		return m.Raw
	}
	var content []block
	if strings.TrimSpace(m.Text) != "" { // the API refuses blank text
		content = append(content, block{"type": "text", "text": m.Text})
	}
	for _, c := range m.ToolCalls {
		content = append(content, block{"type": "tool_use", "id": c.ID, "name": c.Name, "input": c.Input})
	}
	if content == nil {
		return nil
	}
	return content
}

func (b *claudeBlock) thinks() bool {
	return b.fields["type"] == "thinking" || b.fields["type"] == "redacted_thinking"
}

func (Claude) NewDecoder() Decoder { return &claudeDecoder{at: map[int]*claudeBlock{}} }

type claudeDecoder struct {
	blocks  []*claudeBlock
	at      map[int]*claudeBlock
	usage   Usage
	counted bool // usage is the final count
	stop    string
	details struct{ Category, Explanation string }
	ended   bool
	failed  *ProviderError
}

type claudeBlock struct {
	fields block
	text   strings.Builder // text or thinking, by the kind of block
	sign   strings.Builder
	input  strings.Builder
}

type claudeUsage struct {
	Input      *int `json:"input_tokens"`
	Output     *int `json:"output_tokens"`
	CacheRead  *int `json:"cache_read_input_tokens"`
	CacheWrite *int `json:"cache_creation_input_tokens"`
}

func (d *claudeDecoder) Decode(ev WireEvent) ([]StreamEvent, error) {
	var f struct {
		Type    string `json:"type"`
		Index   int    `json:"index"`
		Message struct {
			Usage claudeUsage `json:"usage"`
		} `json:"message"`
		Usage claudeUsage `json:"usage"`
		Block block       `json:"content_block"`
		Delta struct {
			Type        string `json:"type"`
			Text        string `json:"text"`
			Thinking    string `json:"thinking"`
			Signature   string `json:"signature"`
			PartialJSON string `json:"partial_json"`
			StopReason  string `json:"stop_reason"`
			StopDetails *struct {
				Category    string `json:"category"`
				Explanation string `json:"explanation"`
			} `json:"stop_details"`
		} `json:"delta"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(ev.Data, &f); err != nil {
		return nil, err
	}
	switch f.Type {
	case "message_start":
		d.count(f.Message.Usage)
	case "content_block_start":
		b := &claudeBlock{fields: f.Block}
		d.blocks = append(d.blocks, b)
		d.at[f.Index] = b
		if s, _ := f.Block["text"].(string); s != "" {
			b.text.WriteString(s)
			return []StreamEvent{{Type: EventTextDelta, Text: s}}, nil
		}
	case "content_block_delta":
		b := d.at[f.Index]
		if b == nil {
			return nil, fmt.Errorf("a piece of block %d, which never started", f.Index)
		}
		b.text.WriteString(f.Delta.Text + f.Delta.Thinking) // never both
		b.sign.WriteString(f.Delta.Signature)
		b.input.WriteString(f.Delta.PartialJSON)
		if f.Delta.Text != "" {
			return []StreamEvent{{Type: EventTextDelta, Text: f.Delta.Text}}, nil
		}
	case "message_delta":
		d.count(f.Usage)
		d.counted = d.counted || f.Usage.Output != nil
		if f.Delta.StopReason != "" {
			d.stop = f.Delta.StopReason
		}
		if s := f.Delta.StopDetails; s != nil {
			d.details.Category, d.details.Explanation = s.Category, s.Explanation
		}
	case "message_stop":
		d.ended = true
	case "error":
		d.failed = claudeFailure(f.Error.Type, f.Error.Message)
	}
	return nil, nil // the API can add events, and they are not for us
}

// spent returns the count, or nil if the one of the end never came: the count
// of the start leaves out nearly all of the answer.
func (d *claudeDecoder) spent() *Usage {
	if !d.counted {
		return nil
	}
	return &d.usage
}

// count keeps the latest of each number: those of a message_delta are totals.
func (d *claudeDecoder) count(u claudeUsage) {
	for _, n := range []struct {
		from *int
		to   *int
	}{{u.Input, &d.usage.InputTokens}, {u.Output, &d.usage.OutputTokens}, {u.CacheRead, &d.usage.CacheReadTokens}, {u.CacheWrite, &d.usage.CacheWriteTokens}} {
		if n.from != nil {
			*n.to = *n.from
		}
	}
}

func claudeFailure(kind, message string) *ProviderError {
	message = whole(message, maxMessage)
	class := ErrClassProvider
	switch kind {
	case "overloaded_error", "api_error", "timeout_error":
	case "rate_limit_error":
		class = ErrClassRateLimit
	case "authentication_error", "permission_error":
		class = ErrClassAuth
	case "billing_error":
		class = ErrClassQuota
	case "invalid_request_error":
		class = ErrClassBadRequest
		if tooLong(message) {
			class = ErrClassContextSize
		}
	default:
		message = kind + ": " + message
	}
	return newError(class, "the provider failed while answering: %s", message)
}

// Close says how the answer ended.
func (d *claudeDecoder) Close() []StreamEvent {
	fail := func(e *ProviderError) []StreamEvent {
		return []StreamEvent{{Type: EventError, Err: e, Usage: d.spent()}}
	}
	if d.failed != nil {
		return fail(d.failed)
	}
	if !d.ended {
		return fail(newError(ErrClassTransport, "the answer ended before it was complete"))
	}
	done := StreamEvent{Type: EventDone, Usage: d.spent()}
	switch d.stop {
	case "tool_use", "end_turn", "stop_sequence":
	case "max_tokens", "model_context_window_exceeded":
		// The last call can be incomplete, and the ones before it were part of
		// a plan that was cut, so none of them runs.
		done.Truncated = true
		return []StreamEvent{done}
	case "refusal":
		message := "the model declined to answer"
		for _, s := range []string{d.details.Category, d.details.Explanation} {
			if s != "" {
				message += ": " + whole(s, maxMessage)
			}
		}
		return fail(newError(ErrClassRefused, "%s", message))
	case "schema_enforcement_failed":
		return fail(newError(ErrClassProvider, "the answer did not match the schema"))
	default:
		e := newError(ErrClassProvider, "the model stopped for a reason dcode does not know: %q", d.stop)
		e.Retryable = false
		return fail(e)
	}

	var events []StreamEvent
	var raw []block
	for i, b := range d.blocks {
		switch b.fields["type"] {
		case "text":
			// The API sends blank text, and refuses it back. But thinking is
			// tied to all that came before it, so there blank text has to stay.
			if strings.TrimSpace(b.text.String()) == "" && !slices.ContainsFunc(d.blocks[i+1:], (*claudeBlock).thinks) {
				continue
			}
			b.fields["text"] = b.text.String()
		case "thinking":
			b.fields["thinking"], b.fields["signature"] = b.text.String(), b.sign.String()
		case "tool_use":
			input := claudeInput(b.input.String())
			b.fields["input"] = input
			id, _ := b.fields["id"].(string)
			name, _ := b.fields["name"].(string)
			events = append(events, StreamEvent{Type: EventToolCall, ToolCall: &contextengine.ToolCall{ID: id, Name: name, Input: input}})
		}
		raw = append(raw, b.fields)
	}
	if raw != nil {
		data, err := json.Marshal(raw)
		if err != nil {
			return fail(newError(ErrClassProvider, "keep the answer: %v", err))
		}
		done.Raw = data
	}
	return append(events, done)
}

// claudeInput returns the input of a call. The API does not promise that it is
// JSON. If it is not an object, the model gets it back wrapped in one, together
// with the tool's error about the fields that are missing.
func claudeInput(s string) json.RawMessage {
	if strings.TrimSpace(s) == "" {
		return json.RawMessage("{}")
	}
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(s), &object) == nil && object != nil {
		return json.RawMessage(s)
	}
	wrapped, _ := json.Marshal(map[string]string{"INVALID_JSON": s}) // a string always marshals
	return wrapped
}
