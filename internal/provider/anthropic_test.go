package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const sentinel = "sentinel-credential"

func serve(t *testing.T, h http.HandlerFunc) *Provider {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	tr, err := NewAnthropic(server.URL, sentinel, Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	return New(Claude{}, tr)
}

func stream(t *testing.T, ctx context.Context, p *Provider) []StreamEvent {
	t.Helper()
	events, err := p.Stream(ctx, conversation())
	if err != nil {
		t.Fatal(err)
	}
	var all []StreamEvent
	for e := range events {
		all = append(all, e)
	}
	if len(all) == 0 {
		t.Fatal("the stream said nothing")
	}
	return all
}

func sse(frames string) string {
	var b strings.Builder
	for line := range strings.Lines(frames) {
		fmt.Fprintf(&b, "event: x\r\ndata: %s\r\n\r\n", strings.TrimSpace(line))
	}
	return b.String()
}

func TestAnthropicStreams(t *testing.T) {
	var got *http.Request
	var body []byte
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, ": a comment\n\n"+sse(opening+oneCall+ending("tool_use")))
	})
	all := stream(t, t.Context(), p)
	if last := all[len(all)-1]; len(all) != 4 || last.Type != EventDone {
		t.Errorf("got %+v", all)
	}
	if got.Method != "POST" || got.URL.Path != "/v1/messages" || got.Header.Get("x-api-key") != sentinel ||
		got.Header.Get("anthropic-version") != "2026-10-21" || got.Header.Get("Content-Type") != "application/json" {
		t.Errorf("request %s %s", got.Method, got.URL)
	}
	if strings.Contains(string(body), sentinel) || !strings.Contains(string(body), `"stream":true`) {
		t.Error("wrong body")
	}
}

func TestAnthropicStatus(t *testing.T) {
	for _, c := range []struct {
		status  int
		message string
		class   ErrorClass
		retry   bool
	}{
		{400, "bad field", ErrClassBadRequest, false},
		{400, "prompt is too long: 3 tokens", ErrClassContextSize, false},
		{400, "input length and max_tokens exceed context limit", ErrClassContextSize, false},
		{401, "invalid x-api-key", ErrClassAuth, false},
		{402, "no credit", ErrClassQuota, false},
		{403, "not yours", ErrClassAuth, false},
		{404, "model: nope", ErrClassBadRequest, false},
		{413, "too big", ErrClassContextSize, false},
		{429, "slow down", ErrClassRateLimit, true},
		{500, "oops", ErrClassProvider, true},
		{529, "Overloaded", ErrClassProvider, true},
	} {
		p := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("retry-after", "7")
			w.WriteHeader(c.status)
			fmt.Fprintf(w, `{"type":"error","error":{"type":"x","message":%q},"request_id":"req_1"}`, c.message+" "+sentinel)
		})
		all := stream(t, t.Context(), p)
		e := all[0].Err
		if len(all) != 1 || e == nil || !e.Uncharged || e.Class != c.class || e.Retryable != c.retry {
			t.Errorf("%d: %+v", c.status, e)
			continue
		}
		if !strings.Contains(e.Error(), c.message) || !strings.Contains(e.Error(), "req_1") || strings.Contains(e.Error(), sentinel) {
			t.Errorf("%d says %q", c.status, e.Error())
		}
		if want := map[bool]time.Duration{true: 7 * time.Second}[c.class == ErrClassRateLimit]; e.RetryAfter != want {
			t.Errorf("%d: wait %v", c.status, e.RetryAfter)
		}
	}
}

func TestAnthropicErrorThatIsNotJSON(t *testing.T) {
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(502)
		io.WriteString(w, "<html>bad gateway</html>")
	})
	if e := stream(t, t.Context(), p)[0].Err; e.Class != ErrClassProvider || !strings.Contains(e.Message, "502") {
		t.Errorf("got %+v", e)
	}
}

func TestAnthropicConnectionThatBreaks(t *testing.T) {
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, sse(opening))
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	all := stream(t, t.Context(), p)
	if last := all[len(all)-1]; last.Type != EventError || last.Err.Class != ErrClassTransport || !last.Err.Retryable || last.Err.Uncharged || last.Usage != nil {
		t.Errorf("got %+v", last)
	}
}

// What the provider already said it used is not lost with the connection.
func TestAnthropicBreaksAfterTheCount(t *testing.T) {
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, sse(opening+strings.Split(ending("end_turn"), "\n")[0]))
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	all := stream(t, t.Context(), p)
	if last := all[len(all)-1]; last.Type != EventError || last.Usage == nil || last.Usage.OutputTokens != 42 {
		t.Errorf("got %+v", last)
	}
}

func TestAnthropicUnreachable(t *testing.T) {
	server := httptest.NewServer(nil)
	server.Close()
	tr, err := NewAnthropic(server.URL, sentinel, Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	if e := stream(t, t.Context(), New(Claude{}, tr))[0].Err; e.Class != ErrClassTransport || !e.Retryable || !e.Uncharged {
		t.Errorf("got %+v", e)
	}
}

func TestAnthropicSilence(t *testing.T) {
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	p.transport.(*Anthropic).silence = 50 * time.Millisecond
	if e := stream(t, t.Context(), p)[0].Err; e.Class != ErrClassTransport || e.Uncharged || !strings.Contains(e.Message, "nothing arrived") {
		t.Errorf("got %+v", e)
	}
}

func TestAnthropicCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, sse(opening))
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	})
	all := stream(t, ctx, p)
	if last := all[len(all)-1]; last.Err == nil || last.Err.Class != ErrClassCanceled || last.Err.Retryable || last.Err.Uncharged {
		t.Errorf("got %+v", last)
	}
}

func TestAnthropicNeverSendsTheCredentialElsewhere(t *testing.T) {
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	if e := stream(t, t.Context(), p)[0].Err; e == nil || reached {
		t.Errorf("reached the other server: %v; %+v", reached, e)
	}
	for _, base := range []string{"http://example.com", "ftp://localhost", "://", "example.com", "https://user:pass@example.com"} {
		if _, err := NewAnthropic(base, sentinel, Workspace{}); err == nil || strings.Contains(err.Error(), "pass@") {
			t.Errorf("%s: %v", base, err)
		}
	}
	if _, err := NewAnthropic("", "", Workspace{}); err == nil {
		t.Error("no credential was accepted")
	}
	tr, err := NewAnthropic("", sentinel, Workspace{})
	if err != nil || tr.url != "https://api.anthropic.com/v1/messages" {
		t.Errorf("got %v, %v", tr, err)
	}
	if s := fmt.Sprintf("%v %+v %#v", tr, tr, tr); strings.Contains(s, sentinel) {
		t.Error("printing the transport shows the credential")
	}
}

func TestStreamRefusesWhatItCannotEncode(t *testing.T) {
	p := New(Claude{}, nil)
	_, err := p.Stream(t.Context(), Request{Model: "claude-opus-5-6"})
	var e *ProviderError
	if !errors.As(err, &e) || e.Class != ErrClassBadRequest {
		t.Errorf("got %v", err)
	}
}

// A gateway can repeat what it was sent, also where a long message is cut.
func TestAnthropicErrorsNeverHoldTheCredential(t *testing.T) {
	echo := strings.Repeat("x", maxMessage-10) + sentinel
	for name, answer := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(401)
			fmt.Fprintf(w, `{"error":{"message":%q},"request_id":%q}`, echo, sentinel)
		},
		"stream": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, sse(opening+fmt.Sprintf(`{"type":"error","error":{"type":"api_error","message":%q}}`, echo)))
		},
		"refusal": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, sse(opening+fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"category":"x","explanation":%q}}}`, echo)+"\n"+`{"type":"message_stop"}`))
		},
	} {
		all := stream(t, t.Context(), serve(t, answer))
		last := all[len(all)-1]
		if last.Type != EventError || !strings.Contains(last.Err.Message, "xxx") || strings.Contains(last.Err.Message, sentinel[:8]) {
			t.Errorf("%s: %+v", name, last)
		}
	}
}

// A key of the whole organization has to name a workspace in every request.
func TestAnthropicNamesTheWorkspace(t *testing.T) {
	const asks = "This API key is not scoped to a workspace, so this request must include the anthropic-workspace-id header"
	const from = "/home/ana/.config/dcode/config.toml"
	for _, c := range []struct {
		workspace string
		status    int
		answer    string
		says      string // what dcode adds, empty if nothing
	}{
		{"", 400, asks, "set model.anthropic_workspace in config.toml, or DCODE_ANTHROPIC_WORKSPACE"},
		{"wrkspc_01-a", 400, "anthropic-workspace-id header must be a valid workspace ID.", `does not accept the workspace "wrkspc_01-a" for this key`},
		{"wrkspc_01-a", 404, "Workspace `f2454552-bd75` not found.", `does not accept the workspace "wrkspc_01-a" for this key`},
		{"wrkspc_01-a", 404, "model: claude-none", ""},
		{"wrkspc_01-a", 400, "bad field", ""},
		{"", 404, "Workspace `f2454552-bd75` not found.", ""}, // dcode named none, so there is none to correct
	} {
		var sent []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sent = r.Header.Values("anthropic-workspace-id")
			w.WriteHeader(c.status)
			fmt.Fprintf(w, `{"error":{"message":%q}}`, c.answer)
		}))
		defer server.Close()
		tr, err := NewAnthropic(server.URL, sentinel, Workspace{ID: c.workspace, From: from})
		if err != nil {
			t.Fatal(err)
		}
		e := stream(t, t.Context(), New(Claude{}, tr))[0].Err
		if strings.Join(sent, ",") != c.workspace || (c.workspace == "") != (len(sent) == 0) {
			t.Errorf("%q was sent as %q", c.workspace, sent)
		}
		if e == nil || !strings.Contains(e.Message, c.answer) || !strings.Contains(e.Message, c.says) ||
			c.says == "" && !strings.HasPrefix(e.Message, "the provider answered") ||
			strings.Contains(e.Message, from) != (c.says != "" && c.workspace != "") {
			t.Errorf("%q, %q: %+v", c.workspace, c.answer, e)
		}
	}
	for _, bad := range []string{"a b", "a\r\nx-api-key: z", "á"} {
		if _, err := NewAnthropic("", sentinel, Workspace{ID: bad, From: "config.toml"}); err == nil || !strings.Contains(err.Error(), "set in config.toml") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
