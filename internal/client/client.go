// Package client talks to a dcode daemon. It keeps no session state: whoever
// uses it only has to remember how far it has read.
package client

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
	"net/url"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

const (
	callLimit = 10 * time.Second
	firstWait = 100 * time.Millisecond // before reconnecting, doubled each time
	lastWait  = 2 * time.Second
	base      = "http://dcode/v1" // the host is ignored: every call goes to the socket
)

// Error is a request the daemon refused.
type Error struct {
	Status        int
	Code, Message string
}

func (e *Error) Error() string { return e.Message }

// Client calls the daemon behind one socket.
type Client struct {
	socket string
	http   http.Client
}

// New returns a client for the daemon on socket. It does not connect.
func New(socket string) *Client {
	c := &Client{socket: socket}
	c.http.Transport = &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return c.dial(ctx) },
	}
	return c
}

func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	return new(net.Dialer).DialContext(ctx, "unix", c.socket)
}

// Alive reports whether a daemon answers on the socket.
func (c *Client) Alive(ctx context.Context) bool {
	conn, err := c.dial(ctx)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// Create starts a session on workspace, an absolute path.
func (c *Client) Create(ctx context.Context, workspace string) (protocol.Session, error) {
	var s protocol.Session
	err := c.call(ctx, http.MethodPost, "/sessions", protocol.CreateSessionRequest{Workspace: workspace}, &s)
	return s, err
}

// Conversations lists the conversations of workspace, the latest first.
func (c *Client) Conversations(ctx context.Context, workspace string) ([]protocol.Conversation, error) {
	var list protocol.ListConversationsResponse
	err := c.call(ctx, http.MethodGet, "/conversations?workspace="+url.QueryEscape(workspace), nil, &list)
	return list.Conversations, err
}

// Submit starts a turn. What happens in it arrives through Follow.
func (c *Client) Submit(ctx context.Context, id, text string) error {
	return c.call(ctx, http.MethodPost, sessionPath(id, "/turns"), protocol.SubmitTurnRequest{Text: text}, nil)
}

// Interrupt cancels the running turn. It is not an error if there is none.
func (c *Client) Interrupt(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, sessionPath(id, "/interrupt"), nil, nil)
}

// Resolve answers a question of the running turn.
func (c *Client) Resolve(ctx context.Context, id, approvalID string, decision protocol.ApprovalDecision) error {
	path := sessionPath(id, "/approvals/"+url.PathEscape(approvalID))
	return c.call(ctx, http.MethodPost, path, protocol.ResolveApprovalRequest{Decision: decision}, nil)
}

// Note records something the person wrote down.
func (c *Client) Note(ctx context.Context, id, text string) error {
	return c.call(ctx, http.MethodPost, sessionPath(id, "/notes"), protocol.NoteRequest{Text: text}, nil)
}

// Judge records how the conversation went.
func (c *Client) Judge(ctx context.Context, id string, v protocol.Verdict) error {
	return c.call(ctx, http.MethodPost, sessionPath(id, "/verdict"), protocol.VerdictRequest{Verdict: v}, nil)
}

// SetMode changes what the session can do.
func (c *Client) SetMode(ctx context.Context, id, mode string) error {
	return c.call(ctx, http.MethodPost, sessionPath(id, "/mode"), protocol.ModeRequest{Mode: mode}, nil)
}

func sessionPath(id, rest string) string { return "/sessions/" + url.PathEscape(id) + rest }

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	resp, err := c.send(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		_, err := io.Copy(io.Discard, resp.Body) // so the connection is reused
		return err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("read the daemon's answer: %w", err)
	}
	return nil
}

// send returns the response of an accepted request, and an *Error for one the
// daemon refused.
func (c *Client) send(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reach the daemon: %w", err)
	}
	if resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	var refused protocol.Error
	if err := json.NewDecoder(resp.Body).Decode(&refused); err != nil || refused.Code == "" {
		return nil, fmt.Errorf("the daemon answered %s", resp.Status)
	}
	return nil, &Error{Status: resp.StatusCode, Code: refused.Code, Message: refused.Message}
}

// Follow calls onEvent for each event of a session from sequence from on, in
// order and once each, until ctx ends or the daemon refuses. When the
// connection breaks it reconnects where it stopped. onLink receives nil when
// connected and the reason when not. Both are called from this goroutine.
func (c *Client) Follow(ctx context.Context, id string, from uint64, onEvent func(protocol.Event), onLink func(error)) error {
	wait := firstWait
	for {
		before := from
		err := c.stream(ctx, id, &from, onEvent, onLink)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var refused *Error
		if errors.As(err, &refused) && refused.Status < 500 {
			return err
		}
		onLink(err)
		if from > before { // a stream that delivers nothing is not working
			wait = firstWait
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, lastWait)
	}
}

// stream reads one connection until it ends, moving from past what it read.
func (c *Client) stream(ctx context.Context, id string, from *uint64, onEvent func(protocol.Event), onLink func(error)) error {
	resp, err := c.send(ctx, http.MethodGet, sessionPath(id, fmt.Sprintf("/events?from=%d", *from)), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	onLink(nil)

	lines := bufio.NewReader(resp.Body)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return fmt.Errorf("the daemon closed the stream: %w", err)
		}
		data, ok := bytes.CutPrefix(line, []byte("data: "))
		if !ok {
			continue // the id repeats what data says; the rest is pings and blanks
		}
		var e protocol.Event
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("read an event: %w", err)
		}
		onEvent(e)
		*from = e.Seq + 1
	}
}
