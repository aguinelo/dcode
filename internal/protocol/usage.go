package protocol

import "slices"

// ModelCalled records that a model call ended, well or not.
type ModelCalled struct {
	TurnID string `json:"turn_id"`
	Model  string `json:"model"`

	// Usage is nil if the provider never said it. The call can still have
	// been paid for, so this is not the same as zero.
	Usage *Usage `json:"usage,omitempty"`
}

// Usage counts the tokens of a model call, as the provider counted them.
type Usage struct {
	InputTokens      int `json:"input_tokens"` // outside the cache
	OutputTokens     int `json:"output_tokens"`
	CacheReadTokens  int `json:"cache_read_tokens"`
	CacheWriteTokens int `json:"cache_write_tokens"`
}

// Note is something the person wrote down. The model never reads it.
type Note struct {
	Text string `json:"text"`
}

// Verdict is how a conversation went, as the person sees it.
type Verdict string

const (
	VerdictSolved    Verdict = "solved"
	VerdictFixed     Verdict = "fixed" // solved, after the person corrected it
	VerdictAbandoned Verdict = "abandoned"
)

// Verdicts are all of them, in the order they are offered.
var Verdicts = []Verdict{VerdictSolved, VerdictFixed, VerdictAbandoned}

// Valid reports whether v is a verdict there is.
func (v Verdict) Valid() bool { return slices.Contains(Verdicts, v) }

// VerdictGiven records a verdict. The last one of a session counts.
type VerdictGiven struct {
	Verdict Verdict `json:"verdict"`
}

// NoteRequest asks to record a note.
type NoteRequest = Note

// VerdictRequest asks to record a verdict.
type VerdictRequest = VerdictGiven
