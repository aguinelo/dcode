package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	anthropicBase    = "https://api.anthropic.com"
	anthropicVersion = "2026-10-21"
	workspaceHeader  = "anthropic-workspace-id"

	maxFrame     = 32 << 20 // bytes of one event
	maxErrorBody = 64 << 10
	maxMessage   = 1000 // bytes of a provider's message worth showing
)

// Anthropic is the transport of the Messages API.
type Anthropic struct {
	url     string
	client  *http.Client
	place   Workspace
	silence time.Duration // how long nothing may arrive; the API sends pings

	// The credential lives only inside these, so printing the transport
	// cannot show it.
	authorize func(http.Header)
	redact    func(string) string
}

// Workspace is the one of the account to use, for a key that belongs to none.
type Workspace struct {
	ID   string // empty if the key says it
	From string // where the person set it, for the error that asks to correct it
}

// workspaceID is what a workspace looks like. It becomes an HTTP header.
var workspaceID = regexp.MustCompile(`^[A-Za-z0-9_-]*$`)

// NewAnthropic returns a transport to base, or to Anthropic if base is empty.
func NewAnthropic(base, credential string, workspace Workspace) (*Anthropic, error) {
	if !workspaceID.MatchString(workspace.ID) {
		return nil, fmt.Errorf("%q is not the id of a workspace (set in %s)", workspace.ID, workspace.From)
	}
	if credential == "" {
		return nil, errors.New("the provider needs a credential")
	}
	if base == "" {
		base = anthropicBase
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, errors.New("the provider's address is not a URL like " + anthropicBase)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && local(u.Hostname())) {
		return nil, fmt.Errorf("the provider's address has to be https, or the credential would travel in the clear: %s://%s", u.Scheme, u.Host)
	}
	return &Anthropic{
		url:     strings.TrimSuffix(base, "/") + "/v1/messages",
		silence: 5 * time.Minute,
		place:   workspace,
		client: &http.Client{
			// Following one would hand the credential to whoever it names.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		authorize: func(h http.Header) { h.Set("x-api-key", credential) },
		redact:    func(s string) string { return strings.ReplaceAll(s, credential, "[credential]") },
	}, nil
}

func local(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (a *Anthropic) Name() string { return "anthropic" }

// Do sends the request and reads its stream.
func (a *Anthropic) Do(ctx context.Context, wire WireRequest) (<-chan WireEvent, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	quiet := time.AfterFunc(a.silence, func() {
		cancel(newError(ErrClassTransport, "nothing arrived from the provider for %s", a.silence))
	})
	stop := func() {
		quiet.Stop()
		cancel(nil)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url, bytes.NewReader(wire.Body))
	if err != nil {
		stop()
		return nil, err
	}
	a.authorize(req.Header)
	req.Header.Set("anthropic-version", anthropicVersion)
	req.Header.Set("Content-Type", "application/json")
	if a.place.ID != "" {
		req.Header.Set(workspaceHeader, a.place.ID)
	}
	var connected atomic.Bool
	resp, err := a.client.Do(req.WithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})))
	if err != nil {
		defer stop()
		e := a.broken(ctx, "reach the provider", err)
		e.Uncharged = !connected.Load()
		return nil, e
	}
	if resp.StatusCode != http.StatusOK {
		defer stop()
		defer resp.Body.Close()
		return nil, a.refused(resp)
	}

	out := make(chan WireEvent)
	go func() {
		defer close(out)
		defer stop()
		defer resp.Body.Close()
		send := func(e WireEvent) bool {
			select {
			case out <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}
		lines := bufio.NewScanner(resp.Body)
		lines.Buffer(nil, maxFrame)
		for lines.Scan() {
			quiet.Reset(a.silence)
			// Every event is one data line here, and says its type inside.
			data, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:"))
			if !ok {
				continue
			}
			data = bytes.Clone(bytes.TrimSpace(data))
			// What the model says goes back as it came. The rest can end in an
			// error message, and those never hold the credential.
			if !bytes.Contains(data, []byte(`"content_block_`)) {
				data = []byte(a.redact(string(data)))
			}
			if !send(WireEvent{Data: data}) {
				return
			}
		}
		last := WireEvent{Done: true}
		if err := lines.Err(); err != nil {
			last = WireEvent{Err: a.broken(ctx, "read the answer", err)}
		}
		// Not send: after a silence ctx is over, and the reader has to know.
		select {
		case out <- last:
		case <-time.After(time.Second):
		}
	}()
	return out, nil
}

// broken is the error of a connection that failed.
func (a *Anthropic) broken(ctx context.Context, doing string, err error) *ProviderError {
	var cause *ProviderError
	if errors.As(context.Cause(ctx), &cause) {
		return cause
	}
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return newError(ErrClassTransport, "%s: %s", doing, a.redact(err.Error()))
}

// refused is the error of a response that is not a stream.
func (a *Anthropic) refused(resp *http.Response) *ProviderError {
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		RequestID string `json:"request_id"`
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody)) // what is missing only makes the message shorter
	message := "the provider answered " + resp.Status
	if json.Unmarshal(data, &body) == nil && body.Error.Message != "" {
		message += ": " + whole(a.redact(body.Error.Message), maxMessage)
		if body.RequestID != "" {
			message += " (" + a.redact(body.RequestID) + ")"
		}
	}

	class := ErrClassBadRequest
	switch s := resp.StatusCode; {
	case s == http.StatusUnauthorized, s == http.StatusForbidden:
		class = ErrClassAuth
	case s == http.StatusPaymentRequired:
		class = ErrClassQuota
	case s == http.StatusTooManyRequests:
		class = ErrClassRateLimit
	case s == http.StatusRequestEntityTooLarge, s == http.StatusBadRequest && tooLong(message):
		class = ErrClassContextSize
	case s >= 500:
		class = ErrClassProvider
	}
	// The API speaks of a header, or of an id that is not the one that was set,
	// and neither says what to change in dcode.
	named, missing := strings.Contains(message, workspaceHeader), resp.StatusCode == http.StatusNotFound && strings.Contains(message, "Workspace ")
	switch {
	case a.place.ID != "" && (named || missing):
		message = fmt.Sprintf("the provider does not accept the workspace %q for this key. It is set in %s: correct it, or remove it if the key does not need one. %s", a.place.ID, a.place.From, message)
	case named:
		message = "this key belongs to no workspace, so dcode has to name one: set model.anthropic_workspace in config.toml, or DCODE_ANTHROPIC_WORKSPACE. " + message
	}
	e := newError(class, "%s", message)
	e.Uncharged = true
	if seconds, err := strconv.Atoi(resp.Header.Get("retry-after")); err == nil && seconds > 0 && class == ErrClassRateLimit {
		e.RetryAfter = time.Duration(seconds) * time.Second
	}
	return e
}

// tooLong recognises a context over the window. The API has no code for it.
func tooLong(message string) bool {
	return strings.Contains(message, "prompt is too long") || strings.Contains(message, "exceed context limit")
}

func whole(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
