package usage

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/aguinelo/dcode/internal/protocol"
)

// Options says how a report is written.
type Options struct {
	Lang string // "en", or Portuguese
	Days int    // the period, or 0 for one conversation
	Zone *time.Location
}

const (
	shortTitle = 60 // columns
	labelWidth = 12
)

// Write writes one conversation in full, or a period in short.
func Write(w io.Writer, all []Conversation, o Options) error {
	r := &report{Options: o, words: portuguese}
	if o.Lang == "en" {
		r.words = english
	}
	switch {
	case len(all) == 0 && o.Days > 0:
		r.line(r.words.NonePeriod)
	case len(all) == 0:
		r.line(r.words.None)
	case o.Days > 0:
		r.period(all)
	default:
		r.one(all[0])
	}
	_, err := io.WriteString(w, r.String())
	return err
}

type report struct {
	strings.Builder
	Options
	words words
}

func (r *report) line(s string) { r.WriteString(strings.TrimRight(s, " ") + "\n") }

func (r *report) row(label, value string) { r.line(pad(label, labelWidth) + value) }

func (r *report) one(c Conversation) {
	if c.Title != "" {
		r.line(plain(c.Title))
	}
	r.line(c.ID)
	r.line("")
	r.totals(c.Models, c.Totals)
	r.row(r.words.Verdict, r.verdict(c.Verdict))
	for i, n := range c.Notes {
		label := ""
		if i == 0 {
			label = r.words.Notes
		}
		r.row(label, r.note(n))
	}
	r.prices()
}

func (r *report) period(all []Conversation) {
	var sum Totals
	var models []string
	given := map[protocol.Verdict]int{}
	for _, c := range all {
		sum.add(c.Totals)
		given[c.Verdict]++
		for _, m := range c.Models {
			if !slices.Contains(models, m) {
				models = append(models, m)
			}
		}
	}
	var verdicts []string
	for _, v := range append(slices.Clone(protocol.Verdicts), "") {
		if given[v] > 0 {
			verdicts = append(verdicts, fmt.Sprintf("%d %s", given[v], r.verdict(v)))
		}
	}

	r.line(r.plural(r.Days, r.words.LastDay, r.words.LastDays) + ", " + r.plural(len(all), r.words.Conversation, r.words.Conversations))
	r.line("")
	r.totals(models, sum)
	r.row(r.words.Verdict, strings.Join(verdicts, ", "))
	r.line("")

	costs, wide, wideVerdict := make([]string, len(all)), 0, 0
	for i, c := range all {
		costs[i] = r.shortCost(c.Totals)
		wide, wideVerdict = max(wide, ansi.StringWidth(costs[i])), max(wideVerdict, ansi.StringWidth(r.verdict(c.Verdict)))
	}
	notes := false
	for i, c := range all {
		r.line(strings.Join([]string{
			c.ID, c.LastActivity.In(r.Zone).Format(r.words.Day), pad(costs[i], wide+1), pad(r.verdict(c.Verdict), wideVerdict),
			ansi.Truncate(plain(c.Title), shortTitle, "…"),
		}, "  "))
		notes = notes || len(c.Notes) > 0
	}
	if notes {
		r.line("")
		r.line(r.words.Notes)
		for _, c := range all {
			for _, n := range c.Notes {
				r.line(c.ID + "  " + r.note(n))
			}
		}
	}
	r.prices()
}

func (r *report) totals(models []string, t Totals) {
	turns := r.number(t.Turns)
	if t.Duration > 0 {
		turns += r.words.In + r.duration(t.Duration)
	}
	if t.Unfinished > 0 {
		turns += fmt.Sprintf(r.words.Unfinished, t.Unfinished)
	}
	r.row(r.words.Model, plain(strings.Join(models, ", ")))
	r.row(r.words.Turns, turns)
	r.row(r.words.Calls, r.number(t.Calls))
	r.row(r.words.Tokens, fmt.Sprintf(r.words.Use, r.number(t.Tokens.InputTokens), r.number(t.Tokens.OutputTokens),
		r.number(t.Tokens.CacheReadTokens), r.number(t.Tokens.CacheWriteTokens)))
	r.row(r.words.Cost, r.cost(t))
}

// cost never shows less than what is known, nor the unknown as zero.
func (r *report) cost(t Totals) string {
	var missing []string
	if t.Unpriced > 0 {
		missing = append(missing, r.plural(t.Unpriced, r.words.NoPrice, r.words.NoPrices))
	}
	if t.Unknown > 0 {
		missing = append(missing, r.plural(t.Unknown, r.words.NoUse, r.words.NoUses))
	}
	if t.Pending > 0 {
		missing = append(missing, r.plural(t.Pending, r.words.Pending, r.words.Pendings))
	}
	if len(missing) == 0 {
		return r.shortCost(t)
	}
	return r.shortCost(t) + ": " + strings.Join(missing, ", ")
}

func (r *report) shortCost(t Totals) string {
	missing := t.Unpriced + t.Unknown + t.Pending
	switch {
	case t.Calls+t.Pending == 0:
		return r.words.NoCalls
	case missing > 0 && t.Cost == 0:
		return r.words.Unknown
	case missing > 0:
		return r.words.MoreThan + r.money(t.Cost)
	}
	return r.money(t.Cost)
}

func (r *report) money(n Nano) string {
	const unit = 100_000 // a ten-thousandth of a dollar
	tenths := (int64(n) + unit/2) / unit
	if n > 0 && tenths == 0 {
		return r.words.LessThan + "US$ 0" + r.words.Decimal + "0001"
	}
	return fmt.Sprintf("US$ %s%s%04d", r.number(int(tenths/10_000)), r.words.Decimal, tenths%10_000)
}

func (r *report) number(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + r.words.Thousands + s[i:]
	}
	return s
}

func (r *report) duration(d time.Duration) string {
	s := int(d.Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 3600:
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	}
	return fmt.Sprintf("%d h %d min", s/3600, s%3600/60)
}

func (r *report) plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, r.number(n))
}

func (r *report) verdict(v protocol.Verdict) string {
	return map[protocol.Verdict]string{
		protocol.VerdictSolved: r.words.Solved, protocol.VerdictFixed: r.words.Fixed,
		protocol.VerdictAbandoned: r.words.Abandoned, "": r.words.NoVerdict,
	}[v]
}

func (r *report) note(n Note) string {
	return n.At.In(r.Zone).Format(r.words.Day+" 15:04") + "  " + plain(n.Text)
}

func (r *report) prices() {
	day, err := time.Parse(time.DateOnly, PricesFrom)
	if err != nil {
		panic(err) // a constant of this package
	}
	r.line("")
	r.line(fmt.Sprintf(r.words.Prices, day.Format(r.words.Date)))
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// plain puts text on one line, without what would drive the terminal.
func plain(s string) string {
	s = strings.Join(strings.Fields(ansi.Strip(s)), " ")
	return strings.Map(func(r rune) rune {
		if r < ' ' || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, s)
}

type words struct {
	Decimal, Thousands, Day, Date                       string
	Model, Turns, Calls, Tokens, Cost, Verdict, Notes   string
	In, Unfinished, Use                                 string
	NoPrice, NoPrices, NoUse, NoUses, Pending, Pendings string
	Unknown, MoreThan, LessThan, NoCalls                string
	Solved, Fixed, Abandoned, NoVerdict                 string
	LastDay, LastDays, Conversation, Conversations      string
	Prices, None, NonePeriod                            string
}

var portuguese = words{
	Decimal: ",", Thousands: ".", Day: "02/01", Date: "02/01/2006",
	Model: "Modelo", Turns: "Turnos", Calls: "Chamadas", Tokens: "Tokens", Cost: "Custo", Verdict: "Veredito", Notes: "Notas",
	In: " em ", Unfinished: ", %d sem fim", Use: "%s de entrada, %s de saída, %s lidos do cache, %s gravados no cache",
	NoPrice: "1 chamada sem preço na tabela", NoPrices: "%s chamadas sem preço na tabela",
	NoUse: "1 chamada não disse o que usou", NoUses: "%s chamadas não disseram o que usaram",
	Pending: "1 chamada em andamento ou perdida", Pendings: "%s chamadas em andamento ou perdidas",
	Unknown: "desconhecido", MoreThan: "mais de ", LessThan: "menos de ", NoCalls: "nenhuma chamada a um modelo",
	Solved: "resolveu", Fixed: "resolveu com correção", Abandoned: "abandonou", NoVerdict: "sem veredito",
	LastDay: "Último dia", LastDays: "Últimos %s dias", Conversation: "1 conversa", Conversations: "%s conversas",
	Prices: "Preços de %s.", None: "Nenhuma conversa neste projeto ainda.", NonePeriod: "Nenhuma conversa neste projeto neste período.",
}

var english = words{
	Decimal: ".", Thousands: ",", Day: "01-02", Date: time.DateOnly,
	Model: "Model", Turns: "Turns", Calls: "Calls", Tokens: "Tokens", Cost: "Cost", Verdict: "Verdict", Notes: "Notes",
	In: " in ", Unfinished: ", %d with no end", Use: "%s input, %s output, %s read from the cache, %s written to the cache",
	NoPrice: "1 call has no price in the table", NoPrices: "%s calls have no price in the table",
	NoUse: "1 call did not say what it used", NoUses: "%s calls did not say what they used",
	Pending: "1 call running or lost", Pendings: "%s calls running or lost",
	Unknown: "unknown", MoreThan: "more than ", LessThan: "less than ", NoCalls: "no call to a model",
	Solved: "solved", Fixed: "solved after a fix", Abandoned: "abandoned", NoVerdict: "no verdict",
	LastDay: "Last day", LastDays: "Last %s days", Conversation: "1 conversation", Conversations: "%s conversations",
	Prices: "Prices of %s.", None: "No conversation in this project yet.", NonePeriod: "No conversation in this project in this period.",
}
