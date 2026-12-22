package usage

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

// Totals are the numbers of one conversation, or of many added up.
type Totals struct {
	Turns      int
	Unfinished int // turns with no end: they run now, or the daemon died
	Duration   time.Duration
	Calls      int
	Unknown    int // calls whose use nobody told
	Pending    int // calls made and not ended in the record: they run now, or were lost
	Unpriced   int // calls of a model with no known price
	Tokens     protocol.Usage
	Cost       Nano // of the other calls
}

func (t *Totals) add(o Totals) {
	t.Turns += o.Turns
	t.Unfinished += o.Unfinished
	t.Duration += o.Duration
	t.Calls += o.Calls
	t.Unknown += o.Unknown
	t.Pending += o.Pending
	t.Unpriced += o.Unpriced
	t.Tokens.InputTokens += o.Tokens.InputTokens
	t.Tokens.OutputTokens += o.Tokens.OutputTokens
	t.Tokens.CacheReadTokens += o.Tokens.CacheReadTokens
	t.Tokens.CacheWriteTokens += o.Tokens.CacheWriteTokens
	t.Cost += o.Cost
}

// Note is something the person wrote down.
type Note struct {
	At   time.Time
	Text string
}

// Conversation is what one session used and how it went.
type Conversation struct {
	ID, Workspace, Title string
	Models               []string // that answered, or the one of the session
	LastActivity         time.Time
	Verdict              protocol.Verdict // empty if nobody gave one
	Notes                []Note
	Totals
}

// Read computes a conversation from its events. What happened before since is
// left out, except for the title and the verdict, which are of the whole.
func Read(events []protocol.Event, since time.Time) (Conversation, error) {
	r := reading{since: since, open: map[string]bool{}}
	for _, e := range events {
		if err := r.add(e); err != nil {
			return r.c, fmt.Errorf("session %s: read event %d, %s: %w", e.SessionID, e.Seq, e.Type, err)
		}
	}
	if r.running && r.counts {
		r.c.Unfinished++
	}
	if r.running && r.asking && r.model != protocol.ScriptedModel && !r.c.LastActivity.Before(since) {
		r.c.Pending++
	}
	if len(r.c.Models) == 0 && r.model != "" {
		r.c.Models = []string{r.model}
	}
	return r.c, nil
}

type reading struct {
	c     Conversation
	since time.Time
	model string // of the session

	running bool
	counts  bool // the turn started in the period
	started time.Time
	asking  bool            // a model call was made and its use is not recorded yet
	told    bool            // the call of the message being written has its record
	open    map[string]bool // tool calls with no result
}

func (r *reading) add(e protocol.Event) error {
	before := r.c.LastActivity
	r.c.LastActivity = e.At
	switch e.Type {
	case protocol.EventSessionCreated:
		var p protocol.Session
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		r.c.ID, r.c.Workspace, r.model = p.ID, p.Workspace, p.Model
	case protocol.EventTurnStarted:
		var p protocol.TurnStarted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		if r.c.Title == "" {
			r.c.Title = p.Text
		}
		r.running, r.counts, r.started, r.asking = true, !e.At.Before(r.since), e.At, true
		r.told = false
		clear(r.open)
		if r.counts {
			r.c.Turns++
		}
	case protocol.EventMessageDelta:
		r.asking = true
	case protocol.EventModelCalled:
		var p protocol.ModelCalled
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		r.told = true
		r.asking = p.Usage == nil // a call that failed can be made again at once
		if !e.At.Before(r.since) {
			r.called(p)
		}
	case protocol.EventMessageEnded:
		if !r.told && !e.At.Before(r.since) {
			r.asking = true
			r.lost() // a record from before dcode wrote down what calls used
		}
		r.asking, r.told = false, false
	case protocol.EventDoneChecked:
		var p protocol.DoneChecked
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		if p.Reminder != "" {
			r.asking = true // the model is called to read it
		}
	case protocol.EventToolRequested:
		var p protocol.ToolRequested
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		r.open[p.ToolCallID] = true
		r.asking = false
	case protocol.EventToolCompleted:
		var p protocol.ToolCompleted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		delete(r.open, p.ToolCallID)
		r.asking = len(r.open) == 0
	case protocol.EventTurnCompleted:
		var p protocol.TurnCompleted
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		ended := e.At
		if p.Reason == protocol.ReasonDaemonRestart {
			ended = before // the turn stopped then; this was recorded on opening the session again
			if !before.Before(r.since) {
				r.lost()
			}
		}
		if r.counts {
			r.c.Duration += ended.Sub(r.started)
		}
		r.running = false
	case protocol.EventSessionNote:
		var p protocol.Note
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		if !e.At.Before(r.since) {
			r.c.Notes = append(r.c.Notes, Note{e.At, p.Text})
		}
	case protocol.EventSessionVerdict:
		var p protocol.VerdictGiven
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return err
		}
		r.c.Verdict = p.Verdict
	}
	return nil
}

// lost counts the call that was made and has no record of its use, if any.
func (r *reading) lost() {
	if r.asking && r.model != protocol.ScriptedModel {
		r.called(protocol.ModelCalled{Model: r.model})
	}
	r.asking = false
}

func (r *reading) called(p protocol.ModelCalled) {
	c := &r.c
	c.Calls++
	if !slices.Contains(c.Models, p.Model) {
		c.Models = append(c.Models, p.Model)
	}
	if p.Usage == nil {
		c.Unknown++
		return
	}
	cost, known := Cost(p.Model, *p.Usage)
	if !known {
		c.Unpriced++
		cost = 0
	}
	c.add(Totals{Tokens: *p.Usage, Cost: cost})
}

// Select reads the conversations of a workspace that have something since a
// time, the most recently active first. A log that cannot be read is told to
// damaged and left out.
func Select(logs [][]protocol.Event, workspace string, since time.Time, damaged func(error)) []Conversation {
	var all []Conversation
	for _, events := range logs {
		c, err := Read(events, since)
		switch {
		case err != nil:
			damaged(err)
		case c.Workspace == workspace && (c.Turns > 0 || c.Calls > 0 || len(c.Notes) > 0):
			all = append(all, c)
		}
	}
	slices.SortStableFunc(all, func(a, b Conversation) int { return b.LastActivity.Compare(a.LastActivity) })
	return all
}
