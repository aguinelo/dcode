package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

const waitLimit = 10 * time.Second

type runnerFunc func(ctx context.Context, turn session.Turn, emit session.Emit) error

func (f runnerFunc) Run(ctx context.Context, turn session.Turn, emit session.Emit) error {
	return f(ctx, turn, emit)
}

func says(n int, text string) runnerFunc {
	return func(_ context.Context, turn session.Turn, emit session.Emit) error {
		for range n {
			if err := emit(protocol.EventMessageDelta, protocol.MessageDelta{TurnID: turn.ID, Text: text}); err != nil {
				return err
			}
		}
		return nil
	}
}

var hangs = runnerFunc(func(ctx context.Context, _ session.Turn, _ session.Emit) error {
	<-ctx.Done()
	return ctx.Err()
})

// daemon is a server on a real unix socket.
type daemon struct {
	t      *testing.T
	client *http.Client
}

// shortDir returns a temporary directory whose path fits a unix socket.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "dcode-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func unixClient(socket string) *http.Client {
	return &http.Client{Timeout: waitLimit, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}}
}

func startDaemon(t *testing.T, r session.Runner, ping time.Duration) *daemon {
	t.Helper()
	store, err := session.OpenStore(session.Config{Dir: t.TempDir(), Model: "test-model", Runner: r, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(shortDir(t), "s")
	ln, err := listen(socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(newHandler(store, ping))
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	client := unixClient(socket)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
		defer cancel()
		if err := store.Close(ctx); err != nil {
			t.Errorf("close store: %v", err)
		}
		client.CloseIdleConnections()
		srv.CloseClientConnections()
		srv.Close()
	})
	return &daemon{t: t, client: client}
}

// call sends a request and returns the status and the body.
func (d *daemon) call(method, path, body string) (int, string) {
	d.t.Helper()
	req, err := http.NewRequest(method, "http://dcode/v1"+path, strings.NewReader(body))
	if err != nil {
		d.t.Fatal(err)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		d.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		d.t.Fatal(err)
	}
	return resp.StatusCode, string(data)
}

func (d *daemon) create() protocol.Session {
	d.t.Helper()
	status, body := d.call("POST", "/sessions", fmt.Sprintf(`{"workspace":%q}`, d.t.TempDir()))
	if status != http.StatusCreated {
		d.t.Fatalf("create session: %d %s", status, body)
	}
	return parse[protocol.Session](d.t, body)
}

func (d *daemon) submit(id string) protocol.TurnStarted {
	d.t.Helper()
	status, body := d.call("POST", "/sessions/"+id+"/turns", `{"text":"go"}`)
	if status != http.StatusAccepted {
		d.t.Fatalf("submit: %d %s", status, body)
	}
	return parse[protocol.TurnStarted](d.t, body)
}

func parse[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return v
}

type stream struct {
	t     *testing.T
	body  io.ReadCloser
	lines *bufio.Reader
}

// attach opens the event stream of a session. query is empty or "?from=n".
func (d *daemon) attach(id, query string) *stream {
	d.t.Helper()
	resp, err := d.client.Get("http://dcode/v1/sessions/" + id + "/events" + query)
	if err != nil {
		d.t.Fatalf("attach: %v", err)
	}
	d.t.Cleanup(func() { resp.Body.Close() })
	if ct := resp.Header.Get("Content-Type"); resp.StatusCode != http.StatusOK || ct != "text/event-stream" {
		d.t.Fatalf("attach: %d %q", resp.StatusCode, ct)
	}
	return &stream{t: d.t, body: resp.Body, lines: bufio.NewReader(resp.Body)}
}

func (s *stream) line() string {
	s.t.Helper()
	line, err := s.lines.ReadString('\n')
	if err != nil {
		s.t.Fatalf("read stream: %v", err)
	}
	return strings.TrimSuffix(line, "\n")
}

// next reads one event, checking its frame.
func (s *stream) next() protocol.Event {
	s.t.Helper()
	id, data, blank := s.line(), s.line(), s.line()
	raw, ok := strings.CutPrefix(data, "data: ")
	if !ok || blank != "" {
		s.t.Fatalf("frame = %q %q %q", id, data, blank)
	}
	e := parse[protocol.Event](s.t, raw)
	if id != "id: "+strconv.FormatUint(e.Seq, 10) {
		s.t.Fatalf("%q frames event %d", id, e.Seq)
	}
	return e
}

func (s *stream) until(last protocol.EventType) []protocol.Event {
	s.t.Helper()
	var got []protocol.Event
	for {
		e := s.next()
		got = append(got, e)
		if e.Type == last {
			return got
		}
	}
}

func TestServer_CreateAndGetSession(t *testing.T) {
	d := startDaemon(t, says(1, "ok"), time.Hour)
	created := d.create()
	if created.ID == "" || created.State != protocol.SessionStateIdle || created.Model != "test-model" || created.LastSeq != 1 {
		t.Errorf("created = %+v", created)
	}
	status, body := d.call("GET", "/sessions/"+created.ID, "")
	if got := parse[protocol.Session](t, body); status != http.StatusOK || !reflect.DeepEqual(got, created) {
		t.Errorf("GET = %d %+v, want %+v", status, got, created)
	}
}

func TestServer_TwoClientsSeeTheSameEventsInTheSameOrder(t *testing.T) {
	half := make(chan struct{})
	d := startDaemon(t, runnerFunc(func(ctx context.Context, turn session.Turn, emit session.Emit) error {
		if err := says(100, "a")(ctx, turn, emit); err != nil {
			return err
		}
		<-half
		return says(100, "b")(ctx, turn, emit)
	}), time.Hour)
	id := d.create().ID

	early := d.attach(id, "")
	turn := d.submit(id)
	var live []protocol.Event
	for len(live) < 102 {
		live = append(live, early.next())
	}
	late := d.attach(id, "?from=1") // joins in the middle of the turn
	close(half)
	live = append(live, early.until(protocol.EventTurnCompleted)...)
	replayed := late.until(protocol.EventTurnCompleted)

	if !reflect.DeepEqual(live, replayed) {
		t.Fatalf("clients disagree: %d and %d events", len(live), len(replayed))
	}
	if len(live) != 203 {
		t.Errorf("%d events, want 203", len(live))
	}
	for i, e := range live {
		if e.Seq != uint64(i+1) {
			t.Fatalf("event %d has seq %d", i+1, e.Seq)
		}
	}
	if started := parse[protocol.TurnStarted](t, string(live[1].Payload)); started != turn {
		t.Errorf("turn.started = %+v, the request answered %+v", started, turn)
	}
}

func TestServer_ReconnectsWhereItStopped(t *testing.T) {
	d := startDaemon(t, says(5, "x"), time.Hour)
	id := d.create().ID
	d.submit(id)
	all := d.attach(id, "").until(protocol.EventTurnCompleted)
	rest := d.attach(id, "?from=4").until(protocol.EventTurnCompleted)
	if !reflect.DeepEqual(rest, all[3:]) {
		t.Errorf("from=4 gave %d events, want the last %d", len(rest), len(all)-3)
	}
}

func TestServer_ASlowClientDoesNotHoldTheTurn(t *testing.T) {
	const fragments = 3000 // 12 MB, far more than the socket buffers hold
	d := startDaemon(t, says(fragments, strings.Repeat("x", 4096)), time.Hour)
	id := d.create().ID
	slow := d.attach(id, "") // reads nothing until the turn is over
	d.submit(id)

	deadline := time.Now().Add(waitLimit)
	for {
		_, body := d.call("GET", "/sessions/"+id, "")
		if s := parse[protocol.Session](t, body); s.State == protocol.SessionStateIdle && s.LastSeq == fragments+3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the turn is stuck: %s", body)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := slow.until(protocol.EventTurnCompleted); len(got) != fragments+3 {
		t.Errorf("slow client got %d events, want all %d", len(got), fragments+3)
	}
}

func TestServer_DisconnectingDoesNotStopTheTurn(t *testing.T) {
	gone := make(chan struct{})
	d := startDaemon(t, runnerFunc(func(ctx context.Context, turn session.Turn, emit session.Emit) error {
		<-gone
		return says(3, "x")(ctx, turn, emit)
	}), time.Hour)
	id := d.create().ID
	s := d.attach(id, "")
	d.submit(id)
	s.until(protocol.EventTurnStarted)
	s.body.Close()
	close(gone)

	events := d.attach(id, "").until(protocol.EventTurnCompleted)
	if done := parse[protocol.TurnCompleted](t, string(events[len(events)-1].Payload)); done.Reason != protocol.ReasonDone || len(events) != 6 {
		t.Errorf("%d events, reason %q", len(events), done.Reason)
	}
}

func TestServer_PingsAnIdleStream(t *testing.T) {
	d := startDaemon(t, says(1, "x"), 5*time.Millisecond)
	s := d.attach(d.create().ID, "")
	s.next()
	for range 2 {
		if line, blank := s.line(), s.line(); line != ": ping" || blank != "" {
			t.Fatalf("idle stream sent %q %q, want a ping", line, blank)
		}
	}
}

func TestServer_Errors(t *testing.T) {
	d := startDaemon(t, hangs, time.Hour)
	busy, idle := d.create().ID, d.create().ID
	d.submit(busy)
	missing := "01JFMZ7Q8R9S0T1V2W3X4Y5Z6A"

	tests := []struct {
		name, method, path, body string
		status                   int
		code, message            string
	}{
		{"unknown session", "GET", "/sessions/" + missing, "", 404, protocol.CodeSessionNotFound, missing},
		{"events of unknown session", "GET", "/sessions/" + missing + "/events", "", 404, protocol.CodeSessionNotFound, missing},
		{"turn in unknown session", "POST", "/sessions/" + missing + "/turns", `{"text":"x"}`, 404, protocol.CodeSessionNotFound, missing},
		{"id that is a path", "GET", "/sessions/..%2Fx", "", 404, protocol.CodeSessionNotFound, "../x"},
		{"second turn", "POST", "/sessions/" + busy + "/turns", `{"text":"x"}`, 409, protocol.CodeTurnAlreadyActive, "already running"},
		{"empty text", "POST", "/sessions/" + idle + "/turns", `{"text":" \n"}`, 400, protocol.CodeInvalidInput, "text"},
		{"field v0 does not have", "POST", "/sessions/" + idle + "/turns", `{"text":"x","images":[]}`, 400, protocol.CodeInvalidInput, "images"},
		{"malformed body", "POST", "/sessions", `{"workspace":`, 400, protocol.CodeInvalidInput, "body"},
		{"two bodies", "POST", "/sessions", `{"workspace":"/tmp"}{}`, 400, protocol.CodeInvalidInput, "body"},
		{"huge body", "POST", "/sessions/" + idle + "/turns", `{"text":"` + strings.Repeat("x", maxBody) + `"}`, 400, protocol.CodeInvalidInput, "large"},
		{"relative workspace", "POST", "/sessions", `{"workspace":"here"}`, 400, protocol.CodeWorkspaceInvalid, "here"},
		{"from is not a number", "GET", "/sessions/" + idle + "/events?from=x", "", 400, protocol.CodeInvalidInput, "from"},
		{"from is zero", "GET", "/sessions/" + idle + "/events?from=0", "", 400, protocol.CodeInvalidInput, "from"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := d.call(tt.method, tt.path, tt.body)
			got := parse[protocol.Error](t, body)
			if status != tt.status || got.Code != tt.code || !strings.Contains(got.Message, tt.message) {
				t.Errorf("got %d %+v, want %d %s with %q", status, got, tt.status, tt.code, tt.message)
			}
		})
	}
	if _, body := d.call("GET", "/sessions/"+idle, ""); parse[protocol.Session](t, body).LastSeq != 1 {
		t.Errorf("a refused request left an event: %s", body)
	}
}

func TestServer_ListsConversationsOfAWorkspace(t *testing.T) {
	d := startDaemon(t, says(1, "x"), time.Hour)
	a := d.create()
	d.create()
	status, body := d.call("GET", "/conversations?workspace="+a.Workspace, "")
	got := parse[protocol.ListConversationsResponse](t, body)
	if status != http.StatusOK || len(got.Conversations) != 1 || got.Conversations[0].ID != a.ID {
		t.Errorf("list = %d %s", status, body)
	}
	if status, body := d.call("GET", "/conversations?workspace=here", ""); status != 400 || parse[protocol.Error](t, body).Code != protocol.CodeWorkspaceInvalid {
		t.Errorf("relative workspace = %d %s", status, body)
	}
}

func TestServer_InterruptEndsTheTurn(t *testing.T) {
	d := startDaemon(t, hangs, time.Hour)
	id := d.create().ID
	d.submit(id)
	for range 2 {
		if status, body := d.call("POST", "/sessions/"+id+"/interrupt", ""); status != http.StatusNoContent || body != "" {
			t.Fatalf("interrupt = %d %q", status, body)
		}
	}
	events := d.attach(id, "").until(protocol.EventTurnCompleted)
	if done := parse[protocol.TurnCompleted](t, string(events[2].Payload)); done.Reason != protocol.ReasonInterrupted {
		t.Errorf("reason = %q", done.Reason)
	}
	if status, _ := d.call("POST", "/sessions/none/interrupt", ""); status != 404 {
		t.Errorf("unknown session = %d, want 404", status)
	}
}
