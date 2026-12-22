// Package provider talks to a model. A transport knows how bytes travel; a
// family knows how a line of models is spoken to. What leaves the package is
// the same whatever the two are.
package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/contextengine"
)

// Transport carries a request to a provider and brings back its stream.
type Transport interface {
	Name() string

	// Do sends the request. The channel closes after the last event, which has
	// Done or Err set. The caller reads until then or cancels ctx.
	Do(ctx context.Context, wire WireRequest) (<-chan WireEvent, error)
}

// WireRequest is a request as its family wrote it.
type WireRequest struct {
	Body json.RawMessage
}

// WireEvent is one piece of a stream, not yet understood.
type WireEvent struct {
	Data []byte
	Done bool
	Err  error
}

// Family adapts one line of models.
type Family interface {
	Name() string
	Models() []string // the prefixes of the models it speaks to
	DefaultLimits() Limits
	Encode(req Request) (WireRequest, error)
	NewDecoder() Decoder
}

// Decoder turns one stream into events. It has state, and serves one stream.
type Decoder interface {
	Decode(ev WireEvent) ([]StreamEvent, error)

	// Close says how the stream ended: with one EventDone or one EventError.
	Close() []StreamEvent
}

// Limits is what suits a family.
type Limits struct {
	MaxIterations int // model calls in one turn
}

// Request is one model call.
type Request struct {
	Model    string
	Messages []contextengine.Message
	Tools    []contextengine.ToolDef
}

// StreamEventType names what a StreamEvent carries.
type StreamEventType string

const (
	EventTextDelta StreamEventType = "text_delta"
	EventToolCall  StreamEventType = "tool_call"
	EventDone      StreamEventType = "done"
	EventError     StreamEventType = "error"
)

// StreamEvent is a piece of an answer. A stream ends with exactly one
// EventDone or EventError. The calls come right before EventDone, so an answer
// that did not finish asks for nothing.
type StreamEvent struct {
	Type      StreamEventType
	Text      string                  // EventTextDelta
	ToolCall  *contextengine.ToolCall // EventToolCall; its input is a JSON object
	Usage     *Usage                  // the final count; nil if it never came
	Raw       json.RawMessage         // EventDone: see protocol.MessageEnded
	Truncated bool                    // EventDone: it stopped at the limit of an answer
	Err       *ProviderError          // EventError
}

// Usage counts the tokens of a call.
type Usage struct {
	InputTokens      int
	OutputTokens     int
	CacheReadTokens  int
	CacheWriteTokens int
}

// ErrorClass says what kind of failure it is, which decides what to do next.
type ErrorClass string

const (
	ErrClassAuth        ErrorClass = "auth"
	ErrClassQuota       ErrorClass = "quota"
	ErrClassRateLimit   ErrorClass = "rate_limit"
	ErrClassContextSize ErrorClass = "context_size"
	ErrClassBadRequest  ErrorClass = "bad_request"
	ErrClassTransport   ErrorClass = "transport"
	ErrClassProvider    ErrorClass = "provider"
	ErrClassCanceled    ErrorClass = "canceled"
	ErrClassRefused     ErrorClass = "refused"
)

// ProviderError is a failed call. Its message never holds the credential.
type ProviderError struct {
	Class      ErrorClass
	Message    string
	RetryAfter time.Duration // what the provider asked for; only with ErrClassRateLimit
	Retryable  bool          // the same request can work later
	Uncharged  bool          // the provider never got the call, or refused it before answering
}

func (e *ProviderError) Error() string { return e.Message }

func newError(class ErrorClass, format string, args ...any) *ProviderError {
	retry := class == ErrClassRateLimit || class == ErrClassTransport || class == ErrClassProvider
	return &ProviderError{Class: class, Message: fmt.Sprintf(format, args...), Retryable: retry}
}

// FamilyFor finds the family of a model by its name.
func FamilyFor(model string) (Family, error) {
	var known []string
	for _, f := range []Family{Claude{}} {
		for _, prefix := range f.Models() {
			if strings.HasPrefix(model, prefix) {
				return f, nil
			}
			known = append(known, prefix+"*")
		}
	}
	return nil, fmt.Errorf("model %q is not supported; the supported models are %s", model, strings.Join(known, ", "))
}

// Provider is a family over a transport.
type Provider struct {
	family    Family
	transport Transport
}

func New(f Family, t Transport) *Provider { return &Provider{f, t} }

func (p *Provider) Limits() Limits { return p.family.DefaultLimits() }

// Stream makes one model call. An error here means that nothing was sent;
// what fails later is the last event. The channel closes after that event,
// and the caller reads until then or cancels ctx.
func (p *Provider) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	wire, err := p.family.Encode(req)
	if err != nil {
		return nil, newError(ErrClassBadRequest, "write the request: %v", err)
	}
	out := make(chan StreamEvent)
	go func() {
		defer close(out)
		ctx, cancel := context.WithCancel(ctx) // ends the transport whichever way this returns
		defer cancel()
		p.pump(ctx, wire, func(events ...StreamEvent) bool {
			used := spent(events)
			for _, e := range events {
				select {
				case out <- e:
				case <-ctx.Done():
					// Whoever still reads learns why it ended.
					select {
					case out <- StreamEvent{Type: EventError, Usage: used, Err: newError(ErrClassCanceled, "the call was canceled")}:
					case <-time.After(time.Second):
					}
					return false
				}
			}
			return true
		})
	}()
	return out, nil
}

func (p *Provider) pump(ctx context.Context, wire WireRequest, send func(...StreamEvent) bool) {
	frames, err := p.transport.Do(ctx, wire)
	if err != nil {
		send(failure(ctx, err))
		return
	}
	decoder := p.family.NewDecoder()
	for frame := range frames {
		if frame.Err != nil {
			failed := failure(ctx, frame.Err)
			failed.Usage = spent(decoder.Close())
			send(failed)
			return
		}
		if frame.Done {
			break
		}
		events, err := decoder.Decode(frame)
		if err != nil {
			failed := failure(ctx, newError(ErrClassProvider, "read the answer: %v", err))
			failed.Usage = spent(decoder.Close())
			send(failed)
			return
		}
		if !send(events...) {
			return
		}
	}
	send(decoder.Close()...)
}

// spent returns the count that came with events, or nil.
func spent(events []StreamEvent) *Usage {
	for _, e := range events {
		if e.Usage != nil {
			return e.Usage
		}
	}
	return nil
}

func failure(ctx context.Context, err error) StreamEvent {
	e, ok := err.(*ProviderError)
	if !ok {
		e = newError(ErrClassTransport, "%v", err)
	}
	if ctx.Err() != nil {
		uncharged := e.Uncharged
		e = newError(ErrClassCanceled, "the call was canceled")
		e.Uncharged = uncharged
	}
	return StreamEvent{Type: EventError, Err: e}
}
