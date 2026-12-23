// Package server puts sessions on HTTP over a unix socket.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

const (
	pingInterval = 20 * time.Second // below the idle timeout of common proxies
	maxBody      = 1 << 20
)

// inputError is a request the daemon cannot read or that breaks an input rule.
type inputError struct{ message string }

func (e inputError) Error() string { return e.message }

func badInput(format string, args ...any) error { return inputError{fmt.Sprintf(format, args...)} }

type handler struct {
	store *session.Store
	ping  time.Duration
}

func newHandler(store *session.Store, ping time.Duration) http.Handler {
	h := &handler{store: store, ping: ping}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/sessions", h.createSession)
	mux.HandleFunc("GET /v1/sessions/{id}", h.getSession)
	mux.HandleFunc("GET /v1/sessions/{id}/events", h.events)
	mux.HandleFunc("POST /v1/sessions/{id}/turns", h.submitTurn)
	mux.HandleFunc("POST /v1/sessions/{id}/interrupt", h.interrupt)
	mux.HandleFunc("POST /v1/sessions/{id}/approvals/{approval_id}", h.resolveApproval)
	mux.HandleFunc("POST /v1/sessions/{id}/notes", h.note)
	mux.HandleFunc("POST /v1/sessions/{id}/verdict", h.verdict)
	mux.HandleFunc("POST /v1/sessions/{id}/mode", h.mode)
	mux.HandleFunc("GET /v1/conversations", h.listConversations)
	return mux
}

func (h *handler) createSession(w http.ResponseWriter, r *http.Request) {
	var req protocol.CreateSessionRequest
	if err := readBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	sess, err := h.store.Create(req.Workspace)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sess.Info())
}

func (h *handler) getSession(w http.ResponseWriter, r *http.Request) {
	sess, err := h.store.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sess.Info())
}

// submitTurn answers as soon as the turn is recorded. What happens in it is
// read from the events.
func (h *handler) submitTurn(w http.ResponseWriter, r *http.Request) {
	var req protocol.SubmitTurnRequest
	if err := readBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeError(w, badInput("text is empty"))
		return
	}
	sess, err := h.store.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	started, err := sess.Submit(req.Text)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, started)
}

func (h *handler) interrupt(w http.ResponseWriter, r *http.Request) {
	sess, err := h.store.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	sess.Interrupt()
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) resolveApproval(w http.ResponseWriter, r *http.Request) {
	var req protocol.ResolveApprovalRequest
	if err := readBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Decision != protocol.DecisionAllow && req.Decision != protocol.DecisionDeny {
		writeError(w, badInput("decision must be %q or %q, not %q", protocol.DecisionAllow, protocol.DecisionDeny, req.Decision))
		return
	}
	sess, err := h.store.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	if err := sess.Resolve(r.PathValue("approval_id"), req.Decision); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) note(w http.ResponseWriter, r *http.Request) {
	var req protocol.NoteRequest
	if err := readBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeError(w, badInput("text is empty"))
		return
	}
	h.record(w, r, func(s *session.Session) error { return s.Note(req.Text) })
}

func (h *handler) verdict(w http.ResponseWriter, r *http.Request) {
	var req protocol.VerdictRequest
	if err := readBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	if !req.Verdict.Valid() {
		writeError(w, badInput("verdict must be one of %v, not %q", protocol.Verdicts, req.Verdict))
		return
	}
	h.record(w, r, func(s *session.Session) error { return s.Judge(req.Verdict) })
}

func (h *handler) mode(w http.ResponseWriter, r *http.Request) {
	var req protocol.ModeRequest
	if err := readBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	h.record(w, r, func(s *session.Session) error { return s.SetMode(req.Mode) })
}

// record writes to the session of the request and answers with no content.
func (h *handler) record(w http.ResponseWriter, r *http.Request, write func(*session.Session) error) {
	sess, err := h.store.Get(r.PathValue("id"))
	if err == nil {
		err = write(sess)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listConversations(w http.ResponseWriter, r *http.Request) {
	workspace := r.URL.Query().Get("workspace")
	if workspace != "" && !filepath.IsAbs(workspace) {
		writeError(w, fmt.Errorf("%w: %q is not an absolute path", session.ErrWorkspaceInvalid, workspace))
		return
	}
	found, err := h.store.List(workspace)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.ListConversationsResponse{Conversations: found})
}

// events streams the session from ?from= on: first what is recorded, then what
// happens, until the client leaves or the session closes.
func (h *handler) events(w http.ResponseWriter, r *http.Request) {
	from := uint64(1)
	if q := r.URL.Query(); q.Has("from") {
		n, err := strconv.ParseUint(q.Get("from"), 10, 64)
		if err != nil || n == 0 {
			writeError(w, badInput("from must be a sequence number, 1 or more: %q", q.Get("from")))
			return
		}
		from = n
	}
	sess, err := h.store.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	out := http.NewResponseController(w)
	ping := time.NewTicker(h.ping)
	defer ping.Stop()

	// A write or flush fails only when the client is gone, which is not an
	// error of the session, so the stream just ends.
	for {
		events, more := sess.Next(from)
		for _, e := range events {
			if err := writeEvent(w, e); err != nil {
				return
			}
			from = e.Seq + 1
		}
		if err := out.Flush(); err != nil {
			return
		}
		if len(events) > 0 {
			continue
		}
		if more == nil {
			return
		}
		select {
		case <-more:
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
		}
	}
}

func writeEvent(w io.Writer, e protocol.Event) error {
	data, err := json.Marshal(e) // one line: JSON escapes newlines
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "id: %d\ndata: %s\n\n", e.Seq, data)
	return err
}

// readBody reads one JSON value into v. A field v does not have is refused:
// ignoring it would tell the client that something happened when it did not.
func readBody(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badInput("request body: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return badInput("request body has more than one JSON value")
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, protocol.CodeInternal
	var input inputError
	switch {
	case errors.As(err, &input), errors.Is(err, session.ErrMode):
		status, code = http.StatusBadRequest, protocol.CodeInvalidInput
	case errors.Is(err, session.ErrWorkspaceInvalid):
		status, code = http.StatusBadRequest, protocol.CodeWorkspaceInvalid
	case errors.Is(err, session.ErrNotFound):
		status, code = http.StatusNotFound, protocol.CodeSessionNotFound
	case errors.Is(err, session.ErrTurnActive):
		status, code = http.StatusConflict, protocol.CodeTurnAlreadyActive
	case errors.Is(err, session.ErrApprovalNotFound):
		status, code = http.StatusNotFound, protocol.CodeApprovalNotFound
	case errors.Is(err, session.ErrApprovalResolved):
		status, code = http.StatusConflict, protocol.CodeApprovalAlreadyResolved
	case errors.Is(err, session.ErrApprovalExpired):
		status, code = http.StatusGone, protocol.CodeApprovalExpired
	}
	writeJSON(w, status, protocol.Error{Code: code, Message: err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) // fails only when the client is gone
}
