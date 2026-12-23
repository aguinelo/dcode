package tui

import (
	"maps"
	"reflect"
	"slices"
	"strings"
)

// text is everything the interface itself says, in one language. Tool output
// and daemon errors are not here: the model reads them too, and they stay in
// English.
type text struct {
	Decimal                                     string
	Now, Minutes, Hours, Yesterday, Days        string // Minutes, Hours and Days take a number
	Turn, Turns, Open                           string // Turns takes a number
	Continue, NoMatch, Filter, ListHint, MoreUp string
	MoreDown                                    string // MoreUp and MoreDown take a number
	Ask                                         string // takes the workspace
	Working, Interrupted, Refused               string
	Restarted, Stop, Interrupting, QuitAgain    string
	TooManyRounds, Repeated, CutAnswer          string
	MayRun, Answers, Waiting, AnswerFirst       string
	MayNetwork, MayEscape, MayRead, MayWrite    string // in place of MayRun
	ReadFirst                                   string // in place of Answers
	Allowed, Denied, NoAnswer                   string
	Action, Actions                             string // Action takes a duration; Actions a number and a duration
	QueueHint, Below, Line, Lines, MoreLines    string // Below, Lines and MoreLines take a number
	Cut, Scripted, Opening, Disconnected        string
	NoneYet, Placeholder, PlaceholderBusy, Hint string
	HelpSend, HelpNewline, HelpStop, HelpScroll string
	HelpEnds, HelpExpand, HelpSessions          string
	HelpQueue, HelpQuit, HelpClose              string
	HelpNote, HelpVerdict                       string
	HowDidItGo, Solved, Fixed, Abandoned        string
	NoVerdict, Judged, JudgedNow                string // Judged and JudgedNow come before a verdict
	Parked, Noted, EmptyNote, NoTalkYet         string
	HelpLang, LangNow, NoLang                   string // LangNow takes a language; NoLang what was typed and the languages
	HelpMode, HelpNextMode                      string
	ModeNow, NoMode, UnnamedMode                string // ModeNow takes a mode and what it does; NoMode what was typed and the modes; UnnamedMode the sandbox and the modes
	PlanDoes, AssistDoes, AutoDoes              string
	MenuHint, NoCommand                         string // NoCommand takes what was typed and the commands
	StillFails, NotChecked, NoCheck, Verified   string
	Verify                                      string
	Read, Search, List, Edit, Write, Run, Learn string // a tool's name and what it is doing
}

var languages = map[string]text{
	"pt-BR": {
		Decimal: ",",
		Now:     "agora", Minutes: "%d min", Hours: "%d h", Yesterday: "ontem", Days: "%d dias",
		Turn: "1 turno", Turns: "%d turnos", Open: "aberta",
		Continue: "Continuar uma conversa", NoMatch: "Nada com esse filtro.", Filter: "filtrar",
		ListHint: "↑↓ escolhe   Enter abre   Esc volta", MoreUp: "↑ mais %d", MoreDown: "↓ mais %d",
		Ask:     "O que vamos mudar em %s?",
		Working: "Trabalhando", Interrupted: "turno interrompido",
		Refused: "o modelo recusou responder", Restarted: "o daemon parou no meio deste turno",
		TooManyRounds: "o turno chegou ao limite de rodadas; mande continuar se quiser que ele siga",
		Repeated:      "o modelo repetia a mesma ação, então o turno parou",
		CutAnswer:     "a resposta chegou ao tamanho máximo e foi cortada",
		MayNetwork:    "Rodar este comando com acesso à rede?", MayEscape: "Rodar este comando fora do sandbox, sem proteção?",
		MayRead: "Ler este arquivo e mandar para o modelo?", MayWrite: "Alterar este arquivo?",
		MayRun: "Rodar este comando?", Answers: "a permite   d nega",
		ReadFirst: "d nega   PgUp mostra o resto; para permitir, veja o comando inteiro", Waiting: "Esperando sua resposta", AnswerFirst: "responda à pergunta acima",
		Allowed: "você permitiu", Denied: "negado", NoAnswer: "negado, ninguém respondeu a tempo",
		Stop: "^C interrompe", Interrupting: "interrompendo", QuitAgain: "^C de novo para sair",
		Action: "1 ação em %s", Actions: "%d ações em %s",
		QueueHint: "na fila, Esc traz de volta", Below: "%d linhas abaixo   End volta ao fim",
		Line: "1 linha", Lines: "%d linhas", MoreLines: "mais %d linhas, Tab abre", Cut: "cortado",
		Scripted: "roteiro fixo, não é um modelo", Opening: "Abrindo a conversa",
		Disconnected: "Sem conexão com o daemon, tentando de novo", NoneYet: "Nenhuma conversa para continuar, esta é nova",
		Placeholder: "peça uma mudança", PlaceholderBusy: "escreva, a mensagem espera a vez",
		Hint:     "Tab ações   ^R conversas   ? teclas   ^D sair",
		HelpSend: "Envia a mensagem", HelpNewline: "Quebra a linha sem enviar",
		HelpStop: "Interrompe o turno. Sem turno, limpa a linha; de novo, sai", HelpScroll: "Rolam a conversa",
		HelpEnds: "Começo e fim da conversa", HelpExpand: "Abre e fecha as ações",
		HelpSessions: "Escolhe outra conversa. Escreva para filtrar",
		HelpQueue:    "Traz a fila de volta para a linha", HelpQuit: "Sai. A conversa fica gravada",
		HelpClose: "Qualquer tecla volta para a conversa",
		HelpNote:  "Grava o que você escrever depois. O modelo não lê", HelpVerdict: "Diz como a conversa terminou, ou muda o que foi dito",
		HowDidItGo: "Como terminou esta conversa?", Solved: "resolveu", Fixed: "resolveu com correção", Abandoned: "abandonou",
		NoVerdict: "1, 2 ou 3 responde   Esc segue sem responder", Judged: "veredito gravado:", JudgedNow: "agora:",
		HelpLang: "Mostra ou troca o idioma da interface", LangNow: "idioma da interface: %s", NoLang: "não há o idioma %q; há %s",
		HelpMode: "Mostra ou troca o modo: plan, assist ou auto", HelpNextMode: "Passa para o próximo modo",
		ModeNow: "modo %s: %s", NoMode: "não há o modo %q; há %s", UnnamedMode: "a configuração escolheu o sandbox %s, que não é nenhum dos modos; há %s",
		PlanDoes: "só lê e planeja", AssistDoes: "trabalha no projeto, pergunta para sair dele", AutoDoes: "sem sandbox, quase nunca pergunta",
		MenuHint: "↑↓ escolhe   Tab completa   Enter usa   Esc fecha", NoCommand: "não há o comando %s; há %s",
		Parked: "volta quando a linha esvaziar", Noted: "nota gravada", EmptyNote: "escreva a nota depois de /note", NoTalkYet: "ainda não há conversa aberta",
		Read: "Ler|Lendo", Search: "Procurar|Procurando", List: "Listar|Listando",
		Edit: "Editar|Editando", Write: "Escrever|Escrevendo", Run: "Rodar|Rodando", Learn: "Anotar|Anotando", Verify: "Conferir|Conferindo",
		StillFails: "a verificação do projeto ainda falha; o trabalho não terminou",
		NotChecked: "os arquivos mudaram, e a verificação do projeto não rodou",
		NoCheck:    "os arquivos mudaram, e nada foi verificado; diga em DCODE_VERIFY_COMMAND qual comando verifica o projeto",
		Verified:   "verificado",
	},
	"en": {
		Decimal: ".",
		Now:     "now", Minutes: "%d min", Hours: "%d h", Yesterday: "yesterday", Days: "%d days",
		Turn: "1 turn", Turns: "%d turns", Open: "open",
		Continue: "Continue a conversation", NoMatch: "Nothing matches the filter.", Filter: "filter",
		ListHint: "↑↓ choose   Enter opens   Esc goes back", MoreUp: "↑ %d more", MoreDown: "↓ %d more",
		Ask:     "What shall we change in %s?",
		Working: "Working", Interrupted: "turn interrupted",
		Refused: "the model refused to answer", Restarted: "the daemon stopped in the middle of this turn",
		TooManyRounds: "the turn reached its limit of rounds; say continue if you want it to go on",
		Repeated:      "the model kept repeating the same action, so the turn stopped",
		CutAnswer:     "the answer reached its maximum size and was cut",
		MayNetwork:    "Run this command with access to the network?", MayEscape: "Run this command outside the sandbox, with no protection?",
		MayRead: "Read this file and send it to the model?", MayWrite: "Change this file?",
		MayRun: "Run this command?", Answers: "a allows   d denies",
		ReadFirst: "d denies   PgUp shows the rest; to allow it, see the whole command", Waiting: "Waiting for your answer", AnswerFirst: "answer the question above",
		Allowed: "you allowed it", Denied: "denied", NoAnswer: "denied, nobody answered in time",
		Stop: "^C interrupts", Interrupting: "interrupting", QuitAgain: "^C again to quit",
		Action: "1 action in %s", Actions: "%d actions in %s",
		QueueHint: "queued, Esc brings it back", Below: "%d lines below   End goes back",
		Line: "1 line", Lines: "%d lines", MoreLines: "%d more lines, Tab opens", Cut: "cut",
		Scripted: "fixed script, not a model", Opening: "Opening the conversation",
		Disconnected: "No connection to the daemon, trying again", NoneYet: "No conversation to continue, this one is new",
		Placeholder: "ask for a change", PlaceholderBusy: "write, the message waits its turn",
		Hint:     "Tab actions   ^R conversations   ? keys   ^D quit",
		HelpSend: "Sends the message", HelpNewline: "Breaks the line without sending",
		HelpStop: "Interrupts the turn. With no turn, clears the line; again, quits", HelpScroll: "Scroll the conversation",
		HelpEnds: "Start and end of the conversation", HelpExpand: "Opens and closes the actions",
		HelpSessions: "Chooses another conversation. Type to filter",
		HelpQueue:    "Brings the queue back to the line", HelpQuit: "Quits. The conversation stays recorded",
		HelpClose: "Any key goes back to the conversation",
		HelpNote:  "Records what you write after it. The model does not read it", HelpVerdict: "Says how the conversation went, or changes what was said",
		HowDidItGo: "How did this conversation go?", Solved: "solved", Fixed: "solved after a fix", Abandoned: "abandoned",
		NoVerdict: "1, 2 or 3 answers   Esc goes on without answering", Judged: "verdict recorded:", JudgedNow: "now:",
		HelpLang: "Shows or changes the interface language", LangNow: "interface language: %s", NoLang: "there is no language %q; there are %s",
		HelpMode: "Shows or changes the mode: plan, assist or auto", HelpNextMode: "Goes to the next mode",
		ModeNow: "mode %s: %s", NoMode: "there is no mode %q; there are %s", UnnamedMode: "the settings chose the sandbox %s, which is none of the modes; there are %s",
		PlanDoes: "only reads and plans", AssistDoes: "works in the project, asks to leave it", AutoDoes: "no sandbox, almost never asks",
		MenuHint: "↑↓ choose   Tab completes   Enter uses   Esc closes", NoCommand: "there is no command %s; there are %s",
		Parked: "comes back when the line is empty", Noted: "note recorded", EmptyNote: "write the note after /note", NoTalkYet: "there is no open conversation yet",
		Read: "Read|Reading", Search: "Search|Searching", List: "List|Listing",
		Edit: "Edit|Editing", Write: "Write|Writing", Run: "Run|Running", Learn: "Note|Noting", Verify: "Check|Checking",
		StillFails: "the check of the project still fails; the work is not done",
		NotChecked: "files changed, and the check of the project did not run",
		NoCheck:    "files changed, and nothing was checked; say in DCODE_VERIFY_COMMAND which command checks the project",
		Verified:   "checked",
	},
}

// Language picks the interface language: $DCODE_LANG, $LC_ALL, $LANG, and
// pt-BR when none of them names a language there is.
func Language(getenv func(string) string) string {
	for _, name := range []string{"DCODE_LANG", "LC_ALL", "LANG"} {
		if value := getenv(name); value != "" {
			if lang, ok := ParseLanguage(value); ok {
				return lang
			}
			return "pt-BR"
		}
	}
	return "pt-BR"
}

// ParseLanguage reads the name of a language there is, in any of the forms a
// locale takes: en, en_US.UTF-8, pt-br.
func ParseLanguage(s string) (string, bool) {
	name, _, _ := strings.Cut(strings.ToLower(s), ".")
	name, _, _ = strings.Cut(strings.ReplaceAll(name, "_", "-"), "-")
	for _, lang := range Languages() {
		if name == lang[:2] {
			return lang, true
		}
	}
	return "", false
}

// Languages names the languages of the interface.
func Languages() []string { return slices.Sorted(maps.Keys(languages)) }

// toASCII keeps every width: each character becomes exactly one.
var toASCII = strings.NewReplacer(
	"á", "a", "à", "a", "ã", "a", "â", "a", "ç", "c", "é", "e", "ê", "e", "í", "i", "ó", "o", "õ", "o", "ô", "o", "ú", "u",
	"Á", "A", "Ã", "A", "Ç", "C", "É", "E", "Í", "I", "Ó", "O", "Õ", "O", "Ú", "U", "↑", "^", "↓", "v",
)

func words(lang string, ascii bool) text {
	t := languages[lang]
	if ascii {
		v := reflect.ValueOf(&t).Elem()
		for i := range v.NumField() {
			v.Field(i).SetString(toASCII.Replace(v.Field(i).String()))
		}
	}
	return t
}

// tool returns what the screen calls a tool and what it says while the tool
// runs. A tool this client does not know keeps its own name.
func (t text) tool(name string) (label, doing string) {
	known := map[string]string{
		"read": t.Read, "grep": t.Search, "glob": t.List, "edit": t.Edit, "write": t.Write, "bash": t.Run, "remember": t.Learn, verifyTool: t.Verify,
	}
	if label, doing, ok := strings.Cut(known[name], "|"); ok {
		return label, doing
	}
	return name, name
}
