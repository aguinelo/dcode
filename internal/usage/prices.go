// Package usage says what conversations used and cost, and how they went. It
// computes all of it from the events of their logs.
package usage

import "github.com/aguinelo/dcode/internal/protocol"

// PricesFrom is when the prices were read from
// https://platform.claude.com/docs/en/about-claude/pricing.
const PricesFrom = "2026-12-22"

// Nano is money in billionths of a US dollar. Prices per million tokens are
// whole numbers of it per token, so sums are exact.
type Nano int64

// price is what one token costs. Writing to the cache has the price of the
// five-minute cache, the one dcode asks for.
type price struct{ input, output, cacheRead, cacheWrite Nano }

var prices = map[string]price{
	"claude-fable-5-2":  {8_000, 40_000, 200, 10_000},
	"claude-fable-5-1":  {10_000, 50_000, 250, 12_500},
	"claude-fable-5":    {10_000, 50_000, 1_000, 12_500},
	"claude-opus-5-6":   {4_000, 20_000, 200, 5_000},
	"claude-opus-5-5":   {4_000, 20_000, 200, 5_000},
	"claude-opus-5":     {5_000, 25_000, 500, 6_250},
	"claude-opus-4-8":   {5_000, 25_000, 500, 6_250},
	"claude-opus-4-7":   {5_000, 25_000, 500, 6_250},
	"claude-opus-4-6":   {5_000, 25_000, 500, 6_250},
	"claude-sonnet-5-6": {2_000, 10_000, 100, 2_500},
	"claude-sonnet-5-5": {2_000, 10_000, 100, 2_500},
	"claude-sonnet-5":   {2_000, 10_000, 200, 2_500},
	"claude-sonnet-4-6": {3_000, 15_000, 300, 3_750},
	"claude-haiku-5-5":  {100, 500, 10, 125},
	"claude-haiku-4-5":  {1_000, 5_000, 100, 1_250},
}

// long are the prices of a call whose prompt, cache included, is over
// longPrompt tokens. A model that is not here has one price.
var long = map[string]price{"claude-haiku-5-5": {500, 2_500, 50, 625}}

const longPrompt = 100_000

// Cost returns what a call cost. It reports false if the price of the model is
// not known, which is not the same as costing nothing.
func Cost(model string, u protocol.Usage) (Nano, bool) {
	p, known := prices[model]
	if l, ok := long[model]; ok && u.InputTokens+u.CacheReadTokens+u.CacheWriteTokens > longPrompt {
		p = l
	}
	return Nano(u.InputTokens)*p.input + Nano(u.OutputTokens)*p.output +
		Nano(u.CacheReadTokens)*p.cacheRead + Nano(u.CacheWriteTokens)*p.cacheWrite, known
}
