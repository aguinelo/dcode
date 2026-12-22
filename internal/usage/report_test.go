package usage

import (
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

func written(t *testing.T, lang string, days int, all ...Conversation) string {
	t.Helper()
	var b strings.Builder
	if err := Write(&b, all, Options{Lang: lang, Days: days, Zone: time.UTC}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func one(t *testing.T) Conversation {
	return newLog(t, "01ABC", "/w", "claude-opus-5-6").
		start("conserta\to \x1b[31mteste\nagora").used("claude-opus-5-6", 1000, 500, 20000, 3000).end(protocol.ReasonDone).
		note("foi pelo\ncaminho \x1b]0;x\aerrado").wait(3 * time.Minute).start("mais").wait(70 * time.Second).end(protocol.ReasonDone).
		judge(protocol.VerdictFixed).read(time.Time{})
}

func TestWrite_OneConversation(t *testing.T) {
	want := `conserta o teste agora
01ABC

Modelo      claude-opus-5-6
Turnos      2 em 1 min 13 s
Chamadas    1
Tokens      1.000 de entrada, 500 de saída, 20.000 lidos do cache, 3.000 gravados no cache
Custo       US$ 0,0330
Veredito    resolveu com correção
Notas       22/12 12:00  foi pelo caminho errado

Preços de 22/12/2026.
`
	if got := written(t, "pt-BR", 0, one(t)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	en := written(t, "en", 0, one(t))
	for _, want := range []string{"2 in 1 min 13 s", "1,000 input, 500 output", "US$ 0.0330", "solved after a fix", "12-22 12:00", "Prices of 2026-12-22."} {
		if !strings.Contains(en, want) {
			t.Errorf("no %q in\n%s", want, en)
		}
	}
}

func TestWrite_NeverCallsTheUnknownZero(t *testing.T) {
	const m = "claude-opus-5-6"
	start := func() *log { return newLog(t, "s", "/w", m).start("x") }
	for _, c := range []struct {
		name string
		log  *log
		want string
	}{
		{"no price", start().used("claude-new", 5, 6, 0, 0), "desconhecido: 1 chamada sem preço na tabela"},
		{"no use", start().lost(m).lost(m).end(protocol.ReasonError), "desconhecido: 2 chamadas não disseram o que usaram"},
		{"some of each", start().used(m, 250_000, 0, 0, 0).used("claude-new", 5, 6, 0, 0).lost(m).end(protocol.ReasonError),
			"mais de US$ 1,0000: 1 chamada sem preço na tabela, 1 chamada não disse o que usou"},
		{"running", start().say(), "desconhecido: 1 chamada em andamento ou perdida"},
		{"running after a paid one", start().used(m, 250_000, 0, 0, 0).add(protocol.EventToolCompleted, protocol.ToolCompleted{}),
			"mais de US$ 1,0000: 1 chamada em andamento ou perdida"},
		{"no call", newLog(t, "s", "/w", protocol.ScriptedModel).start("x"), "nenhuma chamada a um modelo"},
		{"nearly nothing", start().used("claude-haiku-5-5", 1, 0, 0, 0), "menos de US$ 0,0001"},
		{"much", start().used(m, 0, 61_728_394, 0, 0), "US$ 1.234,5679"},
	} {
		got := written(t, "pt-BR", 0, c.log.read(time.Time{}))
		if !strings.Contains(got, "Custo       "+c.want+"\n") {
			t.Errorf("%s: no %q in\n%s", c.name, c.want, got)
		}
		if !strings.Contains(got, "Veredito    sem veredito\n") {
			t.Errorf("%s: the verdict was made up:\n%s", c.name, got)
		}
	}
	if got := written(t, "pt-BR", 0, start().read(time.Time{})); !strings.Contains(got, "Turnos      1, 1 sem fim\n") {
		t.Errorf("a turn with no end:\n%s", got)
	}
}

func TestWrite_APeriod(t *testing.T) {
	const m = "claude-opus-5-6"
	other := newLog(t, "01DEF", "/w", m).start(strings.Repeat("longo ", 30)).used(m, 1000, 0, 0, 0).end(protocol.ReasonDone).read(time.Time{})
	want := `Últimos 7 dias, 2 conversas

Modelo      claude-opus-5-6
Turnos      3 em 1 min 15 s
Chamadas    2
Tokens      2.000 de entrada, 500 de saída, 20.000 lidos do cache, 3.000 gravados no cache
Custo       US$ 0,0370
Veredito    1 resolveu com correção, 1 sem veredito

01ABC  22/12  US$ 0,0330   resolveu com correção  conserta o teste agora
01DEF  22/12  US$ 0,0040   sem veredito           longo longo longo longo longo longo longo longo longo longo…

Notas
01ABC  22/12 12:00  foi pelo caminho errado

Preços de 22/12/2026.
`
	if got := written(t, "pt-BR", 7, one(t), other); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := written(t, "pt-BR", 1, other); !strings.HasPrefix(got, "Último dia, 1 conversa\n") {
		t.Errorf("got\n%s", got)
	}
}

func TestWrite_Nothing(t *testing.T) {
	if got := written(t, "pt-BR", 0); got != "Nenhuma conversa neste projeto ainda.\n" {
		t.Errorf("got %q", got)
	}
	if got := written(t, "en", 7); got != "No conversation in this project in this period.\n" {
		t.Errorf("got %q", got)
	}
}
