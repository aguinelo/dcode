package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/aguinelo/dcode/internal/protocol"
)

// maxBatch bounds how much is drawn at once. Reading back a long conversation
// takes few frames, and none is so big that keys wait for it.
const maxBatch = 1000

// follower is one subscription to a session. Its messages carry it, so those
// of a session the person has left are recognized and dropped.
type follower struct {
	ctx    context.Context
	cancel context.CancelFunc
	items  chan streamItem
}

// streamItem is an event, a change of connection, or the end of the stream.
type streamItem struct {
	event protocol.Event
	link  *linkState
	ended error
}

type linkState struct{ err error }

type streamMsg struct {
	follow *follower
	items  []streamItem
}

func startFollowing(ctx context.Context, d Daemon, id string) *follower {
	ctx, cancel := context.WithCancel(ctx)
	f := &follower{ctx: ctx, cancel: cancel, items: make(chan streamItem, maxBatch)}
	go func() {
		err := d.Follow(ctx, id, 1,
			func(e protocol.Event) { f.put(streamItem{event: e}) },
			func(err error) { f.put(streamItem{link: &linkState{err}}) })
		f.put(streamItem{ended: err})
	}()
	return f
}

func (f *follower) put(item streamItem) {
	select {
	case f.items <- item:
	case <-f.ctx.Done():
	}
}

// next waits for something to arrive and takes all that has.
func (f *follower) next() tea.Msg {
	var items []streamItem
	select {
	case item := <-f.items:
		items = append(items, item)
	case <-f.ctx.Done():
		return nil
	}
	for len(items) < maxBatch {
		select {
		case item := <-f.items:
			items = append(items, item)
		default:
			return streamMsg{f, items}
		}
	}
	return streamMsg{f, items}
}
