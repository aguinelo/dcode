package loop

import (
	"slices"
	"testing"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
)

func TestLoop_RecordsWhatEachCallUsed(t *testing.T) {
	spent := func(e provider.StreamEvent, n int) provider.StreamEvent {
		e.Usage = &provider.Usage{InputTokens: n, OutputTokens: n + 1, CacheReadTokens: n + 2, CacheWriteTokens: n + 3}
		return e
	}
	cut := done("x")
	cut.Truncated = true
	refused := failed(provider.ErrClassAuth, false)
	refused.Err.Uncharged = true
	want := func(n int) *protocol.Usage {
		return &protocol.Usage{InputTokens: n, OutputTokens: n + 1, CacheReadTokens: n + 2, CacheWriteTokens: n + 3}
	}
	for _, c := range []struct {
		name    string
		answers [][]provider.StreamEvent
		want    []*protocol.Usage
	}{
		{"a good answer", [][]provider.StreamEvent{answer(text("Hi."), spent(done("x"), 10))}, []*protocol.Usage{want(10)}},
		{"a cut answer", [][]provider.StreamEvent{answer(spent(cut, 20))}, []*protocol.Usage{want(20)}},
		{"a refusal by the model", [][]provider.StreamEvent{answer(spent(failed(provider.ErrClassRefused, false), 30))}, []*protocol.Usage{want(30)}},
		{"another try", [][]provider.StreamEvent{answer(failed(provider.ErrClassTransport, true)), answer(text("Hi."), spent(done("x"), 40))}, []*protocol.Usage{nil, want(40)}},
		{"an answer with no end", [][]provider.StreamEvent{answer(text("Hi"))}, []*protocol.Usage{nil}},
		{"a call the provider did not take", [][]provider.StreamEvent{answer(refused)}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []*protocol.Usage
			for _, e := range newBench(t, &script{answers: c.answers}).turn("go") {
				if e.Type != protocol.EventModelCalled {
					continue
				}
				p := payload[protocol.ModelCalled](t, e)
				if p.Model != model || p.TurnID == "" {
					t.Errorf("recorded %+v", p)
				}
				got = append(got, p.Usage)
			}
			same := func(a, b *protocol.Usage) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
			if !slices.EqualFunc(got, c.want, same) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
