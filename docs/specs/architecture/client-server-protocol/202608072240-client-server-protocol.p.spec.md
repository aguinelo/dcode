# Planning: Protocolo Client-Server do dcode

> Contrato técnico. Use **EXATAMENTE** os nomes, campos e tipos definidos aqui.
> Regra de negócio em `202608072240-client-server-protocol.r.spec.md`.

## 1. Nível de estabilidade

> Contrato público carrega nível declarado. Ver `docs/conventions/SDD-HARNESS.pt-BR.md`, seção 5.

| Nível | Significado |
|---|---|
| `experimental` | pode quebrar em qualquer versão, sem changelog |
| `stable` | quebra exige entrada em `changelog/` + incremento de major |
| `frozen` | não muda; só extensão aditiva |

**Estabilidade desta spec na v1: `experimental`.** Promove para `stable` no marco definido no `.i.spec.md`.

## 2. Transporte

| Item | Decisão |
|---|---|
| Camada | HTTP/1.1 sobre **socket de domínio Unix** |
| Corpo | JSON (`application/json`) |
| Fluxo | **SSE** (`text/event-stream`) |
| Prefixo de versão | `/v1` |
| Permissão do socket | `0700`, dono = usuário que iniciou o daemon |

**Por que HTTP+SSE e não gRPC:** sem etapa de codegen no build, alcançável direto por superfície web (desktop e IDE futuros), depurável com `curl --unix-socket`, e cliente HTTP existe em toda linguagem. gRPC seria mais rápido no fio, mas o gargalo aqui é o modelo, não a serialização — otimizar transporte seria otimizar o lugar errado.

## 3. Envelope de evento

```go
// Package: internal/protocol

type EventType string

type Event struct {
    Seq       uint64          `json:"seq"`        // monotônico por sessão, começa em 1
    SessionID string          `json:"session_id"`
    Type      EventType       `json:"type"`
    At        time.Time       `json:"at"`         // RFC 3339, precisão de ms
    Payload   json.RawMessage `json:"payload"`
}
```

- `Seq` é **por sessão**, nunca global. Sem lacunas, sem reuso.
- `At` é excluído de comparação em golden file — é o único campo não determinístico do envelope.
- `Payload` é objeto tipado por `Type`, definido na seção 5.

## 4. Endpoints

Todos sob `/v1`. Estabilidade individual declarada.

| Método | Caminho | Estab. | Descrição |
|---|---|---|---|
| `POST` | `/sessions` | `experimental` | Cria sessão. Devolve `Session`. |
| `GET` | `/sessions` | `experimental` | Lista sessões vivas. |
| `GET` | `/conversations` | `experimental` | Lista as conversas, vivas e gravadas, da atividade mais recente para a mais antiga. Query `workspace` (absoluto) guarda um projeto. Devolve `ListConversationsResponse`. |
| `GET` | `/conversations/events` | `experimental` | **SSE.** A lista inteira primeiro (`snapshot`), depois cada conversa que mudou (`changed`) ou saiu (`removed`). Sem `from`: reconectar recebe outro `snapshot`. |
| `GET` | `/conversations/{id}/events` | `experimental` | Uma página da conversa **gravada**, lida do registro sem carregá-la nem continuá-la. Query `from` (posição, default `1`) e `limit` (de `1` a `ConversationEventsLimit`, que é o default). Devolve `ConversationEventsResponse`. Id fora do alfabeto de `session.ValidID`, `from` ou `limit` fora da faixa → `invalid_input`; registro inexistente → `session_not_found`. |
| `GET` | `/models` | `experimental` | Os modelos que uma sessão pode pedir: o que ela recebe sem pedir nenhum e cada perfil do `models.toml` (o do usuário e o do projeto), cada um dizendo se a família tem medição. Query `workspace` (absoluto, opcional) escolhe o projeto; sem ela, vale a configuração com que o daemon subiu. Devolve `ModelsResponse`. |
| `GET` | `/memory` | `experimental` | O que uma sessão do workspace lê como memória: cada entrada do `.dcode/memory.md` com tipo, assunto, corpo e procedência, se está velha e se a sessão a mostra, e os blocos que não são memória, com o motivo. Query `workspace` (absoluto, obrigatória). Só leitura. Devolve `MemoryResponse`. |
| `GET` | `/skills` | `experimental` | As skills que uma sessão do workspace tem: as do usuário e as do projeto, com o que cada uma declara de si e de onde vem, as retidas marcadas, e os arquivos que não carregaram, com o motivo. Query `workspace` (absoluto, obrigatória). Devolve `SkillsResponse`. |
| `GET` | `/commands` | `experimental` | Os comandos de barra que um cliente do workspace oferece: os do usuário e os do projeto, como a TUI os descobre, cada um com de onde vem e o texto que manda, e os do usuário que o projeto tomou pelo nome. Query `workspace` (absoluto, obrigatória). Só leitura. Devolve `CommandsResponse`. |
| `GET` | `/git` | `experimental` | Onde o workspace está no git agora — topo da árvore, branch, commit, se é worktree ligada e de qual checkout — e cada arquivo mudado desde o último commit, com o estado e as linhas. Query `workspace` (absoluto, obrigatória). Só leitura. Devolve `GitResponse`. |
| `GET` | `/git/diff` | `experimental` | O diff unificado de um arquivo que `/git` lista, com teto. Query `workspace` e `path` (como `/git` o lista). Só leitura. Devolve `GitDiffResponse`. |
| `GET` | `/git/pr` | `experimental` | O PR da branch que o workspace tem agora, pelo `gh`: número, endereço, estado, rascunho e as checagens somadas; e a base que um PR novo teria. Query `workspace` (absoluto, obrigatória). Só leitura. Devolve `GitPRResponse`. |
| `POST` | `/git/pr` | `experimental` | Empurra a branch de agora (`git push -u origin <branch>`, nunca com força) e abre o PR com `gh pr create`. Corpo `CreateGitPRRequest`, que é o que uma pessoa confirmou. Devolve `GitPRResponse` com `201`. Nunca faz merge nem liga auto-merge. `gh` ausente ou sem login → `gh_unavailable`; branch que não pode virar PR → `pr_refused`; pedido malformado → `invalid_input`. |
| `POST` | `/loops` | `experimental` | Começa um `/loop` que o daemon conduz. Corpo `StartLoopRequest` (`args` como foi digitado depois de `/loop`). Devolve `LoopRun` com `201`. Workspace relativo → `workspace_invalid`; argumento sem palavra ou flag desconhecida → `invalid_input`; loop vivo na mesma árvore — o mesmo workspace, dentro ou em volta dele, com os links resolvidos → `loop_already_running`. |
| `GET` | `/loops` | `experimental` | Os loops que o daemon guarda, do mais antigo ao mais novo. Query `workspace` (absoluto, opcional) guarda os loops da mesma árvore pela regra da recusa de `POST /loops` — dentro, em volta, links resolvidos —, para o cliente achar o loop que o bloqueia; workspace que não pode ser lido → `workspace_invalid`. Devolve `ListLoopsResponse`. |
| `GET` | `/loops/events` | `experimental` | **SSE.** Todos os loops primeiro (`snapshot`), depois cada loop que mudou (`changed`). Sem `from`: reconectar recebe outro `snapshot`. Um loop não sai da lista enquanto o daemon vive — o veredito é o que o cliente mostra depois do fim. |
| `POST` | `/loops/{id}/continue` | `experimental` | Tira o loop de `awaiting_review` e abre o trabalho. Fora desse estado → `loop_not_awaiting_review`; id desconhecido → `loop_not_found`. Devolve `LoopRun`. |
| `POST` | `/loops/{id}/stop` | `experimental` | Corpo `StopLoopRequest{when: "now" \| "after_spec"}`. `now` interrompe o turno e encerra; `after_spec` deixa a pasta corrente terminar e não abre a próxima. Loop já terminado responde como terminou. Devolve `LoopRun`. |
| `GET` | `/sessions/{id}` | `experimental` | Detalhe de uma sessão. |
| `DELETE` | `/sessions/{id}` | `experimental` | Encerra e libera a sessão. |
| `GET` | `/sessions/{id}/events` | `experimental` | **SSE.** Query `from` (uint64, default `1`). |
| `POST` | `/sessions/{id}/turns` | `experimental` | Submete entrada do usuário. `409` se já houver turno ativo (RN-8). |
| `POST` | `/sessions/{id}/interrupt` | `experimental` | Cancela o turno em andamento. Idempotente. |
| `POST` | `/sessions/{id}/approvals/{approval_id}` | `experimental` | Resolve pedido de permissão. `409` se já resolvido (RN-4). |
| `POST` | `/sessions/{id}/mode` | `experimental` | Troca o modo comportamental. Corpo `{"mode":"plan"\|"assist"\|"auto"}`. `204` sem corpo; `4xx` nomeando o modo recusado. |
| `POST` | `/sessions/{id}/compact` | `experimental` | Força compactação fora de qualquer turno, ligado ou não o gatilho automático. Sem corpo de entrada. `200` com `CompactResult`; `4xx` se houver turno em andamento (mesma razão de `/exec`: o histórico do motor não tem mutex próprio). |
| `GET` | `/health` | `stable` | Liveness. Sem corpo além de `{"status":"ok"}`. |
| `GET` | `/version` | `stable` | Versão do servidor e do protocolo. |

## 5. Tipos

```go
type SessionState string

const (
    SessionStateIdle     SessionState = "idle"
    SessionStateRunning  SessionState = "running"
    SessionStateBlocked  SessionState = "blocked"  // aguardando aprovação
    SessionStateClosed   SessionState = "closed"
)

type Session struct {
    ID        string       `json:"id"`         // ULID
    State     SessionState `json:"state"`
    Workspace string       `json:"workspace"`  // caminho absoluto, raiz do sandbox
    Model     string       `json:"model"`
    // Family, Transport e BaseURL são o resto do pacote que um nome de perfil
    // resolve (202608072334-provider-adapter.p.spec.md §2.2). Vazio == default
    // da família, a mesma leitura que model.family/model.transport/model.base_url
    // já dão pra um override ausente. Carregado no session.created pra um
    // resume poder reconectar no mesmo endpoint em vez de cair no default.
    Family    string       `json:"family,omitempty"`
    Transport string       `json:"transport,omitempty"`
    BaseURL   string       `json:"base_url,omitempty"`
    // Branch é a branch git do workspace na construção da sessão, lida uma
    // vez pelo mesmo vcs.Read que já monta o prompt. Vazio == sem
    // repositório, git ausente, ou HEAD destacado.
    Branch    string       `json:"branch,omitempty"`
    CreatedAt time.Time    `json:"created_at"`
    LastSeq   uint64       `json:"last_seq"`
    FirstSeq  uint64       `json:"first_seq,omitempty"` // evento mais antigo ainda guardado

    // SandboxMode é o eixo técnico; Mode é o nome que a pessoa escolhe.
    // Vazio quando o par em vigor não é nenhum dos três (§2.1 de
    // sandbox-policy) — vazio é resposta, não campo ausente, e por isso NÃO
    // leva omitempty.
    SandboxMode string `json:"sandbox_mode"`
    Mode        string `json:"mode"`
    // LoopID é o /loop que abriu a sessão, quando foi um. Posto antes do
    // session.created, então a lista de conversas o lê de lá.
    LoopID string `json:"loop_id,omitempty"`
    // ParentID, ProjectID, Role e Owns põem a sessão sob uma orquestradora
    // (202610132000-orchestration.p.spec.md §5.2). Role é "orchestrator",
    // "child" ou "reviewer" (RoleOrchestrator, RoleChild, RoleReviewer;
    // ValidRole recusa o resto). Todos vazios numa sessão que ninguém
    // orquestra — os bytes dela são os de antes.
    ParentID  string   `json:"parent_id,omitempty"`
    ProjectID string   `json:"project_id,omitempty"`
    Role      string   `json:"role,omitempty"`
    Owns      []string `json:"owns,omitempty"`
}

type CreateSessionRequest struct {
    Workspace   string `json:"workspace"`              // absoluto; obrigatório
    Model       string `json:"model,omitempty"`
    SandboxMode string `json:"sandbox_mode,omitempty"` // ver .config.spec.md
}

type SubmitTurnRequest struct {
    Text      string         `json:"text"`
    Images    []TurnImage    `json:"images,omitempty"`    // por valor, nunca caminho
    Documents []TurnDocument `json:"documents,omitempty"` // idem; conferidos na borda
}

type TurnImage struct {
    MediaType string `json:"media_type"`
    Data      string `json:"data"` // base64
}

// TurnDocument é um arquivo lido com o turno. Name é o que a pessoa vê na
// mensagem, nunca um caminho: nome com separador é recusado.
type TurnDocument struct {
    Name      string `json:"name"`
    MediaType string `json:"media_type"` // ver tabela abaixo
    Data      string `json:"data"`       // base64
}

// AttachedDocument é o que turn.started diz de um documento. Nunca os bytes.
type AttachedDocument struct {
    Name      string `json:"name"`
    MediaType string `json:"media_type"`
    Size      int    `json:"size"` // bytes, depois de decodificado
}

type ApprovalDecision string

const (
    ApprovalAllow        ApprovalDecision = "allow"
    ApprovalAllowSession ApprovalDecision = "allow_session" // permite pelo resto da sessão
    ApprovalDeny         ApprovalDecision = "deny"
)

type ResolveApprovalRequest struct {
    Decision ApprovalDecision `json:"decision"`
}

// CompactResult responde a compactação forçada diretamente, ao lado do que
// EventSessionCompacted já carrega a um cliente conectado. O evento nada diz
// quando não havia o que compactar; este é o único lugar que diz.
type CompactResult struct {
    Compacted bool `json:"compacted"`
}

type Error struct {
    Code    string         `json:"code"`    // estável, legível por máquina
    Message string         `json:"message"` // inglês, legível por humano — ver nota
}
```

**Documentos de um turno.** Os tipos são um conjunto fechado, e os limites são
constantes do pacote `protocol`, para o cliente recusar antes de mandar pelos
mesmos números que o daemon confere ao receber.

| `media_type` | Constante | Limite | Conferência | Como chega ao modelo |
|---|---|---|---|---|
| `application/pdf` | `DocumentPDF` | `MaxPDFBytes` = 10 MiB | começa com `%PDF-` | bloco `document` (base64), só em família com `AcceptsPDF()` |
| `text/plain` | `DocumentText` | `MaxTextDocumentBytes` = 256 KiB | UTF-8 válido, sem NUL | escrito na mensagem, antes da pergunta, entre `<document name=… media_type=… boundary=B>` e `</document boundary=B>`, com `B` = 24 hex do SHA-256 dos bytes — toda família |
| `text/markdown` | `DocumentMarkdown` | idem | idem | idem |
| `text/csv` | `DocumentCSV` | idem | idem | idem |

`MaxDocumentsPerTurn` = 5. `MaxDocumentNameBytes` = 255; nome vazio, com `/`
ou `\`, ou com caractere de controle é recusado. Toda recusa da borda é
`invalid_input` e diz o que estava errado. PDF para modelo cuja família não lê
PDF é recusado na submissão, também `invalid_input`, nomeando o modelo.

### 5.0 O `/loop` como recurso do daemon

Os tipos estão em `internal/protocol/loops.go`, e a sequência que eles
descrevem em `loop-command` (changelog `202610141200`).

```go
type StartLoopRequest struct {
    Workspace   string `json:"workspace"`              // absoluto
    Args        string `json:"args"`                   // o que veio depois de /loop, como digitado
    Model       string `json:"model,omitempty"`
    SandboxMode string `json:"sandbox_mode,omitempty"`
}

type LoopRun struct {
    ID        string        `json:"id"`
    Args      string        `json:"args,omitempty"` // o que foi digitado depois de /loop
    Workspace string        `json:"workspace"`
    Goal      string        `json:"goal,omitempty"`
    Protect   []string      `json:"protect,omitempty"`
    State     string        `json:"state"` // surveying | qualifying | awaiting_review | working | finished | stopped | failed
    Specs     []LoopSpecRun `json:"specs"`
    Current   int           `json:"current"`              // índice em Specs; -1 fora de pasta
    SessionID string        `json:"session_id,omitempty"` // a sessão corrente, ou a última
    Verdict   *LoopVerdict  `json:"verdict,omitempty"`    // posto no fim
    Error     string        `json:"error,omitempty"`      // por que um failed não seguiu
    Started   time.Time     `json:"started"`
    Finished  time.Time     `json:"finished,omitempty"`
}

type LoopSpecRun struct {
    Path      string      `json:"path"`
    Phase     string      `json:"phase"` // pending | qualifying | proposed | working | done | unfinished | skipped
    SessionID string      `json:"session_id,omitempty"`
    // O que a pergunta achou da pasta antes de qualquer sessão abrir: o plano
    // que um cliente desenha sem medir de novo. Unmet e Unavailable só quando
    // um objetivo mediu as pastas.
    Criteria    int    `json:"criteria,omitempty"` // ausente é zero
    Unmet       int    `json:"unmet,omitempty"`
    Unavailable int    `json:"unavailable,omitempty"`
    Error       string `json:"error,omitempty"`
    Proposal         string `json:"proposal,omitempty"` // o done.toml escrito
    ProposalCriteria int    `json:"proposal_criteria,omitempty"`
    ProposalSummary  string `json:"proposal_summary,omitempty"`
    Standing  *Completion `json:"standing,omitempty"` // a última palavra desta pasta
}

type LoopVerdict struct {
    Worked     int      `json:"worked"`
    Met        int      `json:"met"`
    Total      int      `json:"total"`
    Unmet      []string `json:"unmet,omitempty"`
    Unchecked  []string `json:"unchecked,omitempty"`
    Unfinished []string `json:"unfinished,omitempty"`
}

type StopLoopRequest struct{ When string `json:"when"` } // "now" | "after_spec"
type ListLoopsResponse struct{ Loops []LoopRun `json:"loops"` }
type LoopChange struct {
    Kind  string    `json:"kind"` // snapshot | changed
    Loops []LoopRun `json:"loops,omitempty"`
    Loop  *LoopRun  `json:"loop,omitempty"`
}
```

`Conversation` ganha `loop_id,omitempty`, lido do `session.created`: a lista e
a grade sabem que uma conversa pertence a um loop sem ler outro fluxo.

### 5.1 Tipos de evento

| `type` | Payload | Quando |
|---|---|---|
| `session.created` | `Session` | criação |
| `session.context` | `{"instructions":string,"tools":[{"name":string,"description":string,"schema":object}],"commit"?:string}` | uma vez por sessão, antes da primeira chamada ao modelo: o começo de toda requisição, gravado para que retomar mande os mesmos bytes |
| `turn.started` | `{"turn_id":string,"text":string,"documents"?:[]AttachedDocument,"origin"?:string}` | entrada aceita; `text` é o que foi pedido, `documents` os arquivos lidos com ele; `origin` é quem abriu o turno — ausente é a pessoa, `children` é o harness trazendo à orquestradora os relatos dos filhos (`orchestration` .p §10) |
| `message.delta` | `{"turn_id":string,"text":string}` | fragmento de texto do modelo |
| `message.ended` | `{"turn_id":string,"raw":any?}` | o modelo terminou uma mensagem, depois do último texto e da última chamada dela. `raw` é a mensagem como o provedor a mandou: só o adaptador do provedor a lê, e nenhum cliente a mostra (`provider-adapter` RN-10) |
| `tool.requested` | `{"turn_id":string,"tool_call_id":string,"name":string,"input":object}` | modelo pediu ferramenta |
| `tool.approval_required` | `ApprovalRequest` | cruzou fronteira do sandbox (RN-4) |
| `tool.approval_resolved` | `{"approval_id":string,"decision":ApprovalDecision}` | decisão registrada |
| `tool.completed` | `{"tool_call_id":string,"ok":bool,"output":string,"truncated":bool}` | ferramenta terminou |
| `turn.completed` | `{"turn_id":string,"reason":string}` | `reason`: `done`, `interrupted`, `error`, `refused` (o modelo recusou responder; um `session.error` de código `refused` vem antes, com o que o provedor disse), `daemon_restart` (o daemon parou com o turno aberto; posto na reabertura da sessão sob o próprio id, como primeiro evento novo, para o turno nunca sumir) |
| `done.proposed` | `DoneProposal` (`done-qualifier` §6.1) | a última proposta do turno qualificador foi medida e escrita no `done.toml`, com o número dela e as anteriores em `earlier`, sem medição; aviso, nada espera resposta |
| `plan.updated` | `{"items":[{"id":int,"text":string,"status":string,"blocked":string}]}` | plano criado ou alterado |
| `session.renamed` | `{"name":string}` | nome que uma pessoa deu à conversa; vazio devolve o título derivado |
| `progress` | `{"turn_id":string,"tool_call_id":string?,"kind":string,"done":int,"total":int?}` | quão longe algo que roda já foi |
| `session.compacted` | `{"from_seq":uint64,"to_seq":uint64}` | compactação de contexto (ADR-03) |
| `session.mode_changed` | `{"previous":string?,"mode":string,"sandbox_mode":string}` | modo comportamental trocado; `previous` vazio quando não havia de onde vir. `sandbox_mode` é a metade técnica que a troca instalou — carregada, e não derivada pelo cliente, porque a tabela do §2.1 de `sandbox-policy` tem uma casa só |
| `done.checked` | `{"turn_id":string,"cycle":int,"met":[string]?,"unmet":[string]?,"unavailable":[string]?,"moved":string,"stall":int,"stall_limit":int,"undone":[string]?,"touched_protected":[string]?,"output":string?,"truncated":bool?,"reminder":string?}` | cada conferência da definição de pronto dentro de um turno (`agent-loop` RN-10); `cycle` conta de 1 dentro do turno; `moved` é `first`, `forward`, `stalled` ou `backward`; `stall` é o contador de conferências sem avanço contra `stall_limit`; `undone`, os arquivos que o laço devolveu numa conferência que quebrou critério. Nomes, nunca contagem de testes. Turno que não escreveu nada não confere e não emite |
| `model.called`, `session.note`, `session.verdict` | `usage-measurement` .p §1 | uso de uma chamada ao modelo, nota e veredito da pessoa |
| `session.error` | `Error` | falha não atribuível a um turno |

Os eventos da orquestradora — `child.started`, `child.state`, `child.completed`, `review.verdict`,
`gate.measured`, `question.asked`, `question.answered`, `merge.completed`, `merge.refused`,
`main.health` — e os tipos que eles carregam (`Project`, `Child`, `Question` e o resto) moram em
`internal/protocol/orchestrate.go` e são definidos na `202610132000-orchestration.p.spec.md`
§§5.2–5.3; não se repetem aqui. Vão só no log de uma sessão `role: orchestrator`.

```go
type ApprovalRequest struct {
    ApprovalID      string    `json:"approval_id"`
    TurnID          string    `json:"turn_id"`
    ToolCallID      string    `json:"tool_call_id"`
    Tool            string    `json:"tool"`
    Command         string    `json:"command,omitempty"`          // comando renderizado, quando houver
    BoundaryCrossed string    `json:"boundary_crossed"`           // "network" | "workspace_write" | "filesystem_read" | "command" (sem sandbox, todo comando é a fronteira)
    ExpiresAt       time.Time `json:"expires_at"`                 // quando a pergunta expira negada (RN-5); posto antes de o evento sair. Zero: quem responde não tem prazo
}
```

> **Idioma de `Error.Message`: inglês.** É string voltada ao usuário final de um projeto internacional, e a política de idioma (`docs/conventions/LANGUAGE.pt-BR.md`) trata as specs como documento interno — não como fonte do texto de produto. `Code` é o identificador estável para máquina; `Message` é o texto para humano. Localização, se um dia existir, se pendura em `Code`, nunca em `Message`.

### 5.2 A lista de conversas

Uma conversa é uma sessão como uma lista a mostra: viva neste daemon, ou gravada
em disco (`internal/protocol/conversations.go`). O resumo é dobrado dos eventos
que vão para o registro, pelo mesmo código venham eles ao vivo ou lidos do
arquivo.

```go
type Conversation struct {
    ID            string       `json:"id"`
    Title         string       `json:"title"`           // o nome dado, senão a primeira pergunta, senão o da conversa que esta continua
    Named         bool         `json:"named,omitempty"` // Title é um nome escolhido
    Workspace     string       `json:"workspace"`
    Branch        string       `json:"branch,omitempty"`
    Model         string       `json:"model,omitempty"`
    State         SessionState `json:"state"`           // o da sessão viva agora, ou "recorded"
    Live          bool         `json:"live"`
    Turns         int          `json:"turns"`           // turnos concluídos
    Verification  string       `json:"verification,omitempty"` // o selo do último turno concluído
    Added, Removed, Files int                            // o que as ferramentas mudaram, somado como a barra da TUI soma
    Started       time.Time    `json:"started"`
    LastActivity  time.Time    `json:"last_activity"`
    LastEvent     EventType    `json:"last_event,omitempty"` // o último que moveu a conversa, nunca um fragmento de texto
    ContinuedFrom string       `json:"continued_from,omitempty"`
    LoopID        string       `json:"loop_id,omitempty"`
    // Os quatro da Session, lidos do session.created dela: um filho gravado
    // continua dizendo de quem é depois que o daemon que o rodou se foi.
    ParentID      string       `json:"parent_id,omitempty"`
    ProjectID     string       `json:"project_id,omitempty"`
    Role          string       `json:"role,omitempty"`
    Owns          []string     `json:"owns,omitempty"`
}

type ConversationChange struct {
    Kind          string         `json:"kind"` // "snapshot" | "changed" | "removed"
    Conversations []Conversation `json:"conversations,omitempty"` // snapshot
    Conversation  *Conversation  `json:"conversation,omitempty"`  // changed
    ID            string         `json:"id,omitempty"`            // removed
}
```

Abrir uma conversa gravada é continuá-la numa sessão nova
(`CreateSessionRequest.Resume`): nada sobrevive a quem o criou.

Ler uma conversa gravada não é continuá-la: `GET /conversations/{id}/events`
devolve os eventos do registro, uma página por vez.

```go
const ConversationEventsLimit = 5000 // teto e default de uma página

type ConversationEventsResponse struct {
    Events []Event `json:"events"`         // a leitura do Carry, numerada de 1 sob o id da conversa
    Total  int     `json:"total"`          // quantos eventos a leitura inteira tem
    Next   uint64  `json:"next,omitempty"` // onde a próxima página começa; zero quando esta é a última
}
```

### 5.3 Os modelos que uma sessão pode pedir

O menu de modelo de uma sessão (`internal/protocol/models.go`). Cada escolha é
resolvida pelo caminho que monta a sessão — a cadeia de configuração do
workspace (`optionsFor`), o nome aplicado como num `CreateSessionRequest.Model`
(`applyModelRequest`) e o provider que a sessão comporia (`buildProvider`) —,
então o que o menu oferece é o que a sessão abre.

```go
type ModelChoice struct {
    Name      string `json:"name"`               // o que pedir: o nome do perfil; no padrão, o modelo
    Model     string `json:"model"`
    Family    string `json:"family"`             // resolvida: a configurada, senão a que reivindica o prefixo do modelo; vazia só quando nenhuma reivindica
    Transport string `json:"transport"`          // resolvido: o configurado, senão o preferido da família
    BaseURL   string `json:"base_url,omitempty"` // o endpoint configurado; vazio é o do transporte
    Window    int    `json:"window,omitempty"`   // a janela da sessão que pedir este nome: a configurada, senão a da família
    Measured  bool   `json:"measured"`           // provider.Unmeasured(family) == "", para uma escolha com que a sessão pode ser montada
    Notice    string `json:"notice,omitempty"`   // sem medição: o texto de provider.Unmeasured, ou por que nenhuma sessão pode ser montada
}

type ModelsResponse struct {
    Default  ModelChoice   `json:"default"`  // o que a sessão recebe quando não pede modelo
    Profiles []ModelChoice `json:"profiles"` // os perfis, por nome; nenhum é [], nunca null
}
```

Nenhuma escolha carrega credencial: nem a chave, nem a máscara, nem a impressão
digital dela, nem de onde ela veio.

### 5.4 A memória e as skills de um workspace

O que a visão de equipe do desktop mostra de um workspace
(`internal/protocol/memory.go`, `internal/protocol/skills.go`). As duas
respostas são lidas pelas chamadas que montam a sessão: a memória pelo
`memory.Read`, com o `knownCommits` para o que está velho e o corte do `Render`
(`memory.Hidden`); as skills pelas pastas do `skillDirs` — as mesmas que o `New`
carrega — e pelo `behavior.LoadSkills`, com o mesmo teto de bytes.

```go
type MemoryEntry struct {
    Kind    string `json:"kind"`              // gotcha, decision ou convention
    Subject string `json:"subject"`           // com o tipo, a identidade que a memória tem
    Body    string `json:"body,omitempty"`
    Learned string `json:"learned,omitempty"` // procedência; vazia numa memória escrita à mão
    Commit  string `json:"commit,omitempty"`
    Stale   bool   `json:"stale"`             // o commit não existe mais no repositório (memory.Stale)
    Shown   bool   `json:"shown"`             // a sessão lê: memória ligada, arquivo legível, dentro do teto
}

type MemoryMalformed struct {
    Line   string `json:"line"`
    Reason string `json:"reason"` // memory.Diagnose: o que falta ou sobra no cabeçalho
}

type MemoryResponse struct {
    Path       string            `json:"path"`        // relativo ao workspace: .dcode/memory.md
    Exists     bool              `json:"exists"`      // ausente é o caso comum: lista vazia, nunca erro
    Enabled    bool              `json:"enabled"`     // memory.enabled
    MaxEntries int               `json:"max_entries"` // memory.max_entries
    Entries    []MemoryEntry     `json:"entries"`     // na ordem do arquivo, a mais antiga primeiro; nenhuma é []
    Malformed  []MemoryMalformed `json:"malformed"`   // nenhum é []
    Unreadable string            `json:"unreadable,omitempty"` // por que o arquivo não pôde ser lido
}

type SkillInfo struct {
    Name      string   `json:"name"`
    WhenToUse string   `json:"when_to_use"`
    Triggers  []string `json:"triggers,omitempty"`
    Source    string   `json:"source"` // "user" ou "project"; a do projeto vence pelo nome
    Path      string   `json:"path"`   // relativo à pasta de skills da origem
    Held      bool     `json:"held"`   // pede a fronteira: a sessão pergunta a alguém antes de carregar
    Claims    []string `json:"claims,omitempty"`
}

type SkillNotice struct {
    Source string `json:"source"`
    Path   string `json:"path"`
    Reason string `json:"reason"`
}

type SkillsResponse struct {
    Enabled bool          `json:"enabled"` // behavior.skills_enabled
    Skills  []SkillInfo   `json:"skills"`  // por nome; nenhuma é []
    Notices []SkillNotice `json:"notices"` // nenhum é []
}
```

Nenhuma das duas carrega nada além do arquivo de memória do workspace e do que
cada skill declara de si: nem a chave, nem o corpo de uma skill, nem a
configuração ao lado.

### 5.5 O git de um workspace

O que o painel de contexto do desktop mostra da pasta de uma conversa
(`internal/protocol/git.go`), lido pelo `vcs.ReadTree` e pelo `vcs.FileDiff`
quando alguém pergunta, e nunca guardado. Só leitura: nada aqui prepara,
commita ou troca de branch. O que empurra é o PR (§5.5.1), e só a pedido que
uma pessoa confirmou.

```go
type GitFile struct {
    Path    string `json:"path"`    // relativo ao topo da árvore, com barras
    Status  string `json:"status"`  // modified, added, deleted, untracked ou conflicted
    Added   int    `json:"added"`
    Removed int    `json:"removed"`
    Binary  bool   `json:"binary"`  // sem linhas: zero aqui não é "nada mudou"
}

type GitResponse struct {
    Repository   bool      `json:"repository"`              // falso: a pasta não está em repositório
    Root         string    `json:"root,omitempty"`          // topo da árvore de trabalho
    Branch       string    `json:"branch,omitempty"`        // a de agora; vazia quando Detached
    Detached     bool      `json:"detached"`
    Head         string    `json:"head,omitempty"`          // commit abreviado; vazio antes do primeiro
    Worktree     bool      `json:"worktree"`                // Root é uma worktree ligada
    MainCheckout string    `json:"main_checkout,omitempty"` // o checkout principal, ou a pasta git de um repositório bare
    Files        []GitFile `json:"files"`                   // por caminho; nenhum é []
    Truncated    bool      `json:"truncated"`               // havia mais de 1000
}

type GitDiffResponse struct {
    Path      string `json:"path"`
    Status    string `json:"status"`
    Diff      string `json:"diff"`      // como o git escreve, sem cor
    Binary    bool   `json:"binary"`
    Truncated bool   `json:"truncated"` // cortado numa linha depois de Limit
    Limit     int    `json:"limit"`     // GitDiffLimit, 256 KiB
}
```

A comparação é contra o último commit — contra a árvore vazia num repositório
sem commit —, com o que está preparado e o que não está juntos: é o que a pasta
tem que o commit não tem. Os arquivos são da pasta, não de uma conversa: duas
conversas na mesma pasta veem a mesma lista.

### 5.5.1 O PR de uma branch

O PR da branch que a pasta tem agora (`internal/protocol/git.go`), lido e aberto
pelo `vcs.ReadPR` e pelo `vcs.CreatePR` através do `gh` que a pessoa já tem
logado. O daemon nunca vê o token: quem fala com o GitHub é o `gh`.

```go
type GitChecks struct {
    State   string `json:"state"`   // pass, fail, pending ou none
    Passed  int    `json:"passed"`
    Failed  int    `json:"failed"`
    Pending int    `json:"pending"`
    Skipped int    `json:"skipped"` // terminou skipped ou neutral: nem verde nem vermelha
}

type GitPR struct {
    Number int       `json:"number"`
    URL    string    `json:"url"`
    Title  string    `json:"title"`
    State  string    `json:"state"` // open, closed ou merged
    Draft  bool      `json:"draft"`
    Base   string    `json:"base"`
    Head   string    `json:"head"`
    Checks GitChecks `json:"checks"`
}

type GitPRResponse struct {
    Branch string `json:"branch"`       // a de agora
    Base   string `json:"base"`         // a branch padrão: a do clone (origin/HEAD), ou a que o GitHub diz
    PR     *GitPR `json:"pr,omitempty"` // ausente: a branch não tem PR
}

type CreateGitPRRequest struct {
    Workspace string `json:"workspace"` // absoluto
    Title     string `json:"title"`     // uma linha, até 256 caracteres
    Body      string `json:"body"`      // até 65536 bytes
    Base      string `json:"base"`      // vazia: GitPRResponse.Base
    Draft     bool   `json:"draft"`
}
```

A soma das checagens: falha vence pendente, pendente vence aprovada; `none` é
PR sem checagem que passou, falhou ou espera. Uma palavra que o GitHub
inventar depois conta como falha, nunca como aprovada.

Abrir é a única rota de git que muda algo fora da máquina, e por isso o pedido
é o que uma pessoa confirmou, campo por campo: o cliente mostra título, corpo,
base e branch antes de mandar. A ordem é sempre a mesma — conferir o pedido,
o `gh` e o login, a branch, o `origin`, a base, um PR já aberto e se há o que
propor; só então `git push -u origin <branch>`; só então `gh pr create`. Tudo o
que pode recusar recusa antes do push.

### 5.6 Os comandos de um workspace

Os comandos de barra definidos pelo usuário (`internal/protocol/commands.go`),
descobertos pelo `config.DiscoverCommands` — a mesma chamada com que a TUI os
descobre ao abrir, com o mesmo teto (`config.CommandMaxBytes`) — quando alguém
pergunta, e nunca guardados.

```go
type CommandInfo struct {
    Name        string `json:"name"`
    Description string `json:"description"` // vazia: o arquivo não disse nada de si
    Source      string `json:"source"`      // "user" ou "project"; o do projeto vence pelo nome
    Path        string `json:"path"`        // o arquivo, sob a pasta commands da origem
    Body        string `json:"body"`        // o texto que invocar o comando manda
}

type CommandsResponse struct {
    Commands  []CommandInfo `json:"commands"`  // por nome; nenhum é []
    Overrides []string      `json:"overrides"` // os nomes que o projeto tomou do usuário; nenhum é []
}
```

O corpo viaja, ao contrário do de uma skill: um comando é um texto que a pessoa
invoca, e invocá-lo é mandar esse texto. O cliente o expande como o
`config.Expand` — `$ARGUMENTS` trocado pelo que veio depois do nome, ou o que
veio depois acrescentado após uma linha em branco — e manda o resultado como
mensagem. Quais nomes o cliente atende sozinho (os embutidos dele) é decisão do
cliente: um embutido de mesmo nome vence lá, e a lista não adivinha quais são.

## 6. Fluxo de aprovação

Implementa RN-4 e RN-5, ligando ADR-02 a ADR-04.

1. Modelo pede ferramenta → `tool.requested`.
2. Executor avalia a política contra a fronteira do sandbox.
3. Dentro da fronteira → executa sem perguntar.
4. Cruzando a fronteira → sessão vai a `blocked`, emite `tool.approval_required` com `ExpiresAt` já posto, **o turno para**.
5. Qualquer cliente anexado envia `POST .../approvals/{approval_id}`.
6. Primeira resposta vence; as demais recebem `409 approval_already_resolved`.
7. Emite `tool.approval_resolved`; sessão volta a `running`.
8. Sem resposta até `ExpiresAt` → **negado** (RN-5), emite `tool.approval_resolved` com `deny`.

> A fronteira é aplicada pelo sistema operacional (ADR-02); este protocolo só transporta a decisão. Um cliente **nunca** amplia o sandbox — só responde dentro da política já vigente.

## 7. Semântica do fluxo SSE

- Cada evento SSE tem `id:` igual ao `Seq` e `data:` com o `Event` serializado.
- `from` menor que o primeiro `Seq` retido em memória é lido do registro da sessão, quando há registro; sem registro → `410 events_expired`.
- Servidor envia comentário `: ping` a cada 20s para manter proxies e conexões ociosas vivas.
- Desconexão não afeta a sessão (RN-1). Reconectar com `from = último Seq recebido + 1`.
- Sem `Last-Event-ID`: a reposição é sempre explícita via `from`, para que o comportamento seja idêntico entre reconexão e primeira conexão.
- O fluxo da lista (`/conversations/events`) não tem `Seq` nem `from`: abre com o `snapshot` e manda só mudanças. Quem fica para trás é desligado e reconecta para outro `snapshot`, que se aplica como o primeiro.

## 8. Códigos de erro

| `code` | HTTP | Significado |
|---|---|---|
| `session_not_found` | 404 | id inexistente ou já encerrada |
| `turn_already_active` | 409 | viola RN-8 |
| `no_active_turn` | 409 | correção (`steer`) para um turno que não está rodando — mande como mensagem |
| `invalid_input` | 400 | pedido que o daemon não consegue ler ou que viola uma regra de entrada (corpo malformado, base64 inválido, parâmetro fora do formato), com o que estava errado |
| `approval_not_found` | 404 | a sessão existe, a pergunta não |
| `approval_already_resolved` | 409 | outro cliente decidiu antes |
| `approval_expired` | 410 | prazo esgotado; já negado |
| `events_expired` | 410 | `from` anterior à retenção |
| `workspace_invalid` | 400 | caminho não absoluto ou inacessível |
| `max_sessions_reached` | 503 | limite do `.config.spec.md` |
| `loop_already_running` | 409 | já há um `/loop` vivo na árvore do workspace — nele, dentro ou em volta dele (dois loops na mesma árvore medem o trabalho um do outro) |
| `loop_not_awaiting_review` | 409 | `continue` num loop que não espera revisão — em geral, outro cliente continuou antes |
| `loop_not_found` | 404 | id de loop que o daemon não guarda |
| `gh_unavailable` | 503 | o `gh` não está no `PATH` do daemon, ou está sem login; a mensagem diz qual |
| `pr_refused` | 409 | a branch não pode virar PR agora — HEAD destacado, sem `origin`, a própria base, nada a propor, base desconhecida no clone, PR já aberto, push recusado —, com o motivo |
| `project_not_found` | 404 | id de projeto que o daemon não tem |
| `orchestrator_unavailable` | 503 | `orchestrator.enabled` falso, ou gravação de sessões desligada; a mensagem diz qual |
| `owns_overlap` | 409 | `owns` que se cruzam, no lote ou com filho vivo; os caminhos na mensagem |
| `outside_owns` | 409 | diff do filho fora do `owns`; os caminhos na mensagem |
| `max_children_reached` | 503 | o lote passaria de `orchestrator.max_children` vivos |
| `model_not_allowed` | 400 | perfil fora da lista do papel |
| `main_red` | 409 | merge com a main vermelha ou desconhecida |
| `gate_stale` | 409 | main ou branch andou entre o gate e o merge |
| `gate_undeclared` | 409 | nem `orchestrator.gate_command` nem `verify.command` |
| `ceiling_reached` | 409 | o gasto do projeto chegou a `orchestrator.token_ceiling` |
| `child_in_pipeline` | 409 | `steer_child` num filho em `in_review` ou `pr` |
| `question_not_found` | 404 | id que a fila de perguntas não tem |
| `question_already_answered` | 409 | o primeiro que responde leva |
| `internal` | 500 | falha não classificada |

Os treze acima de `internal` são da orquestração (`202610132000-orchestration.p.spec.md` §5.4), que
diz onde cada um é dado; estão aqui porque todo código tem uma linha nesta tabela e um status em
`httpStatus`.

## 9. Invariantes verificáveis






- `progress` é o único evento que não é fato: ele entra no log e no registro como `message.delta`, com `Seq`, em vez de abrir buraco na sequência.
- Nomear escreve no registro da própria conversa, e o nome morre com a transcrição que ele nomeia.
- Conversa que não está carregada é nomeada no arquivo: a sequência é lida antes de acrescentar, nunca presumida.
- Conversa **carregada** é nomeada pelo log dela, como todo fato observável: quem está anexado recebe o `session.renamed` ao vivo.
- No registro de conversa carregada, o nome entra no lugar dele na sequência do log, e nenhum `seq` se repete.
- Sessão que fecha entre ser encontrada e ser nomeada recusa o nome com `session_not_found`, em vez de responder sucesso por um log que ninguém mais lê.
- Conversa carregada e conversa gravada são nomeadas pelas mesmas regras.
- Renomear duas vezes é mudar de ideia: o último nome vence.
- Nome vazio devolve o título derivado; não é erro.
- Caractere de controle não chega ao registro.
- Nome longo demais é **recusado**, não aparado.
- Nomear conversa inexistente diz isso, e não cria registro.
- Chamada de ferramenta se anuncia no instante em que o nome é conhecido, antes de os argumentos terminarem.
- Argumentos que chegam são reportados em **bytes**, sem total, e com passo — fragmento abaixo do passo não vira evento.
- Consumidor que ignora os dois eventos novos vê exatamente a sequência que via antes.
- Varredura reporta quão longe foi, e o relato nomeia a chamada de onde veio.
- `grep` conhece a lista antes de varrer e diz `n de N`; `glob` está descobrindo e manda só a contagem.
- Duas varreduras rodando juntas não reportam uma pela outra: o relator viaja no contexto da chamada, não no estado da sessão.
- Ferramenta reporta sem perguntar se alguém escuta; contexto sem relator não é erro.
- `kind` vem de um conjunto fechado, para o cliente dizer no idioma de quem lê em vez de imprimir o do daemon.
- O turno reporta a rodada contra o teto, e o teto viaja junto da contagem.
- Um lote reporta quantas chamadas rodam juntas contra o teto de concorrência da sessão.
- Turno que respondeu numa passada não reporta rodada nenhuma.
- Progresso nunca entra no contexto enviado ao modelo.
- Turno carrega imagem por valor (base64 + tipo), nunca caminho: o daemon pode estar em outra máquina.
- Base64 malformado é recusado na borda, não chega à sessão como bytes vazios.
- Imagem conta no orçamento de contexto; faixa que a ignora deriva em silêncio.
- Cada família declara se lê imagem; a genérica diz **não**, porque nada aqui pode saber.
- Documento de turno é conferido na borda — tipo, nome, tamanho e quantidade, pelos limites que o protocolo declara — e cada recusa é `invalid_input` dizendo o quê.
- PDF é reconhecido pelos bytes (`%PDF-`), nunca pelo nome; texto tem de ser UTF-8 sem NUL.
- PDF para modelo cuja família não lê PDF recusa o turno na submissão, nomeando o modelo; o arquivo nunca some em silêncio.
- Dialeto que não carrega PDF recusa codificar a mensagem em vez de mandá-la sem o arquivo.
- Cada família declara se lê PDF; só `claude` diz **sim**.
- Claude recebe PDF como bloco `document` em base64, com o nome do arquivo como título.
- Arquivo de texto vai para toda família, escrito antes da pergunta entre marcadores que o nomeiam.
- Corpo de documento não fecha o próprio bloco: os marcadores carregam uma fronteira tirada dos bytes do arquivo, e o nome vai escapado.
- PDF pesa no contexto pelas páginas, e PDF cujas páginas não se veem pesa uma.
- `turn.started` nomeia os documentos — nome, tipo e tamanho — e nunca carrega os bytes.
- Desfazer restaura o que o **último** turno mudou; turno novo substitui o conjunto.
- Arquivo alterado depois do turno é recusado, nunca sobrescrito — e a recusa é por arquivo, não do lote.
- Desfazer durante um turno em curso é recusado.
- Continuar cria sessão **nova** carregando a conversa; a antiga acabou com o cliente que a rodou.
- Continuar sessão inexistente falha; nunca começa em branco em silêncio.
- `CreateSessionRequest.Model` vazio, junto de `Resume`, reconecta ao pacote (`model`, `family`, `transport`, `base_url`, `window`) que a sessão retomada de fato usava — lido do `session.created` dela, não do default do daemon. `Model` presente sempre vence, retomando ou não.
- O pacote de origem só é aplicado com `family` presente. Um registro sem esse campo — de antes de ele existir — cai pro default do daemon em vez de tentar reconstruir com um modelo sem família nenhuma, o que falharia a construção da sessão inteira.
- `Session.Branch` é lido uma vez, na construção — o mesmo `vcs.Read` que já monta o prompt — e nunca de novo: duas leituras de git numa sessão só podem discordar. Não faz parte do pacote de modelo (`Family`/`Transport`/`BaseURL`) nem é restaurado num resume — é um fato do workspace, não do modelo, e a sessão nova de um resume lê o seu próprio.
- A conversa continuada entra no log da sessão nova atrás de `session.resumed`, com a sequência e o id dela.
- Ela entra no log **e não no registro**: o registro guarda o marcador, e ler um registro segue a cadeia para trás. Cópia faria cada continuação copiar todas as anteriores.
- Uma cadeia que aponta para si mesma é lida uma vez e não trava.
- Continuar uma continuação carrega a conversa inteira, não só o último trecho.
- Chamada de ferramenta sem resultado não entra no histórico reconstruído.
- Lote de chamadas é reconstruído inteiro: uma mensagem do assistente com todas as chamadas que tiveram resultado, seguida de um resultado por chamada, e todo resultado responde a uma chamada dessa mensagem.
- Os resultados de um lote voltam na ordem em que as chamadas foram feitas, não na ordem em que terminaram — a do histórico ao vivo (RN-3 do agent-loop).
- Conversa de orquestrador continuada por sessão comum volta com as chamadas a ferramentas que a sessão nova não tem (`delegate`, `children`, `ask`) junto dos seus resultados: o par fica inteiro como histórico, nunca pela metade.
- Listagem de sessões vem do registro em disco, ordenada da mais recente, filtrada pelo workspace por default.
- Sessão é titulada pela primeira pergunta; sem pergunta ainda, aparece assim mesmo.
- Arquivo sem `session.created` não é registro e não entra na listagem.
- Transcrição junta os fragmentos de texto numa resposta só, e mostra compactação, recusa e aprovação.
- `turn.started` carrega o texto pedido; sem ele o log tem as respostas e nenhuma pergunta.
- Cliente que não digitou vê a pergunta ao anexar, porque ela vem do evento e não de eco local.
Toda linha aqui é caso de teste obrigatório em `go test`. Ver seção 2 do `.r.spec.md`.

- `Seq` é estritamente crescente e sem lacunas, por sessão.
- Reproduzir de `from=1` gera exatamente a mesma sequência de eventos que a observação ao vivo, ignorando `At`.
- Sessão reaberta ou aparada pela retenção é acompanhada pelo fluxo de qualquer `from` que o registro guarde: o que ficou fora da memória vem do disco, o resto ao vivo, cada evento uma vez.
- Nenhum evento é emitido após `turn.completed` do mesmo `turn_id`, exceto de outro turno.
- Sessão em `blocked` não emite `message.delta`.
- Cliente desanexado durante turno não altera a sequência final de eventos.
- Duas resoluções concorrentes da mesma aprovação: exatamente uma retorna `200`, a outra `409`.
- `POST /sessions/{id}/exec` roda um comando que a **pessoa** digitou, pela mesma ferramenta, sob a mesma fronteira: `!` é atalho por cima do modelo, nunca por cima do sandbox.
- A resposta de criação descreve a sessão **depois** de a conversa continuada estar nela: `last_seq` conta os eventos carregados e `first_seq` é o mais antigo que sobreviveu à retenção.
- Aprovação expirada produz exatamente um `tool.approval_resolved` com `deny`.
- `tool.approval_required` sai com `expires_at` já posto, e é o mesmo instante em que a sessão nega a pergunta que ninguém respondeu.
- `POST /sessions/{id}/mode` anuncia a troca pelo log como `session.mode_changed`, carregando de onde veio: quem anexa depois lê o modo do log, não de uma chamada que perdeu.
- Modo desconhecido é recusado com `4xx` que **nomeia o que foi enviado**, antes de chegar ao motor, e deixa o modo em vigor intacto.
- A lista de conversas junta as vivas e as gravadas, cada uma uma vez: a viva com o estado de agora, a gravada como `recorded`.
- O fluxo da lista abre com o retrato inteiro e depois manda só o que mudou no que uma lista mostra; texto chegando em fragmentos não é mudança.
- Conversa que termina continua na lista, como gravada, e o fluxo diz.
- Registro é relido para a lista só quando o arquivo mudou, e só ele.
- A linha viva e a linha gravada de uma conversa são dobradas pelo mesmo código: terminar não muda o que a lista diz dela além de que terminou.
- Conversa gravada é lida do registro sem ser carregada, a cadeia inteira e numerada de 1 sob o id dela, como uma sessão que a continuasse a reproduziria.
- Id de conversa é nome de arquivo dentro da pasta de registros e nada mais: fora do alfabeto fechado, é recusado com `invalid_input` antes de tocar o disco.
- Corpo ou parâmetro que o daemon não consegue ler é erro de quem pediu, em toda rota: `400 invalid_input` com o que estava errado, nunca `500 internal`.
- Marcador `session.resumed` que nomeia id fora da pasta não é seguido.
- Página de conversa gravada tem teto; `limit` acima dele é recusado, não aparado, e página que não chega ao fim diz onde continuar.
- Ler conversa sem registro diz que ela não existe; daemon sem transcrições recusa dizendo por quê, nunca responde conversa vazia.
- Nomear conversa que não está carregada segura o id pela mesma regra: id que sairia da pasta é recusado com `invalid_input` e nenhum registro recebe o nome.
- Continuar uma conversa (`resume`) segura o id pela mesma regra: id que sairia da pasta é recusado com `invalid_input` antes de qualquer registro ser lido.
- `GET /models` lista o modelo que uma sessão do workspace recebe sem pedir nenhum e os perfis do `models.toml` dela — o do usuário e o do projeto, por nome; sem `workspace`, vale a configuração com que o daemon subiu.
- Escolha do menu é a sessão que ela abre: pedir o nome monta a sessão com o modelo e a janela que o menu prometeu.
- Modelo de família sem medição diz isso antes de ser escolhido: `measured` falso e, em `notice`, a admissão da própria família (`provider.Unmeasured`).
- Perfil com que nenhuma sessão pode ser montada continua no menu, sem medição e com o motivo em `notice` — o mesmo com que a sessão recusaria.
- A lista de modelos nunca carrega a chave: nem ela, nem a máscara, nem a impressão digital, nem de onde ela veio; e os campos são um conjunto declarado, para campo novo ser decisão e não vazamento.
- Workspace relativo, inexistente ou com configuração ilegível é recusado com `workspace_invalid` e o motivo, nunca respondido com a configuração do daemon no lugar.
- `GET /memory` lista o que uma sessão do workspace lê como memória: cada entrada com tipo, assunto, corpo e procedência, marcada `stale` e `shown` como o prefixo da sessão a marca e a mostra.
- Arquivo de memória ausente é lista vazia, `exists` falso, e não é falha.
- Bloco de memória malformado é listado com o motivo, ao lado das memórias que leram, nunca descartado em silêncio.
- `GET /skills` lista as skills do usuário e as do projeto, a do projeto vencendo pelo nome, cada uma com o que declara de si e de onde vem.
- Skill listada e não retida é skill que o índice da sessão do workspace carrega: as duas saem das mesmas pastas.
- Skill que pede a fronteira é listada como retida, com o que pede; a lista não responde a pergunta que é de uma pessoa.
- Arquivo de skill que não carrega é listado entre os avisos, com a origem, o caminho e o motivo.
- Memória e skills nunca carregam a chave, o corpo de uma skill ou a configuração ao lado; os campos são um conjunto declarado.
- Memória e skills recusam workspace ausente, relativo, inexistente ou com configuração ilegível com `workspace_invalid` e o motivo.
- Daemon sem o gancho de memória ou de skills recusa dizendo por quê, nunca responde lista vazia.
- `GET /commands` lista os comandos do usuário e os do projeto, o do projeto vencendo pelo nome e dito em `overrides`, cada um com de onde vem e o texto que manda.
- Comando listado é o comando que a TUI resolve no mesmo workspace: os dois saem do mesmo `config.DiscoverCommands`, com o mesmo teto.
- Arquivo de comando que não carrega recusa a lista com o motivo, como recusa a partida da TUI; nunca uma lista sem ele.
- Comandos nunca carregam a chave, a configuração ao lado nem a pasta de configuração do usuário; os campos são um conjunto declarado.
- Comandos recusam, com `workspace_invalid` e o motivo, workspace ausente, relativo, inexistente ou com configuração ilegível.
- Daemon sem o gancho de comandos recusa dizendo por quê, nunca responde lista vazia.
- `GET /git` lista cada arquivo que o git dá como mudado desde o último commit, preparado ou não, com o estado e as linhas, e a branch de **agora**, não a do início da sessão.
- Worktree ligada diz que é, e nomeia o checkout principal do repositório.
- HEAD destacado não vira branch chamada `HEAD`.
- Repositório sem commit compara contra a árvore vazia: o que ele guarda é novo, não erro.
- Arquivo binário é marcado, não contado como zero linhas.
- Pasta fora de repositório é dita com `repository` falso, nunca como árvore limpa.
- Sem git no `PATH` do daemon, as duas rotas recusam dizendo isso, nunca respondem "não é repositório".
- `GET /git/diff` dá o diff unificado de um arquivo mudado, cortado numa linha depois de `limit` bytes e dizendo `truncated`.
- Diff de caminho que o git não lista como mudado é recusado com `invalid_input`: a rota lê mudança, nunca um arquivo qualquer pelo nome.
- As rotas de git recusam, com `workspace_invalid` e antes de rodar o git, workspace que falta, que é relativo ou que não existe.
- Ler o git de uma pasta nunca roda programa que a configuração do repositório nomeia: o `core.fsmonitor` é desligado em toda leitura.
- `GET /git/pr` responde o PR da branch de agora, com número, endereço, estado, rascunho e as checagens somadas numa palavra e em contagens.
- Branch sem PR é resposta, não falha: `pr` ausente, e a base que um PR novo teria.
- A base padrão é a que o clone conhece (`origin/HEAD`); só quando ele não sabe o `gh` pergunta ao GitHub.
- A soma nunca diz `pass` com uma checagem vermelha: falha vence pendente, pendente vence aprovada, e palavra desconhecida conta como falha.
- `POST /git/pr` empurra com `git push -u origin <branch>`, nunca com força, e só depois roda `gh pr create` com o título, o corpo e a base confirmados; nada faz merge nem liga auto-merge.
- Rascunho pedido é aberto como rascunho.
- `POST /git/pr` responde `201` com o PR aberto, lido de volta pelo `gh pr view`.
- Push que o remoto recusa é dito com o que o git disse, nenhum PR é aberto, e o remoto fica como estava.
- HEAD destacado, repositório sem `origin`, a própria base, branch sem commit que a base não tenha, base que o clone não conhece e branch com PR já aberto são recusados com `pr_refused` e o motivo, antes de qualquer push.
- Sem `gh` no `PATH`, ou com `gh` sem login, ler e abrir PR falham dizendo qual dos dois, nunca respondem "sem PR".
- Cada recusa das rotas de PR carrega o código de quem ela é: `gh_unavailable`, `pr_refused` ou `invalid_input`.
- Título vazio, de mais de uma linha ou longo demais, corpo acima do teto e base que não é nome de branch são recusados com `invalid_input` antes de o `gh` ou um push rodar.
- O `gh` roda sem shell, sem terminal na entrada, com as perguntas desligadas e sem o `GH_REPO` do ambiente do daemon.
- As rotas de PR recusam, com `workspace_invalid` e antes de o git ou o `gh` rodarem, workspace que falta, que é relativo ou que não existe.
- O caminho padrão do socket não depende do ambiente: sem `DCODE_SOCKET`, é `/tmp/dcode-<uid>/dcode.sock` para um terminal, uma sessão SSH e um app aberto pelo Dock.
- A pasta do socket padrão é do usuário e só dele: de outro dono, aberta a outros ou symlink, é recusada com o motivo, e nada escuta nem conecta nela.
- `dcode socket` imprime o caminho em uso, para um cliente perguntar ao binário em vez de copiar a regra.
- Cada conferência da definição de pronto dentro de um turno sai como `done.checked`, antes do `turn.completed`, numerada a partir de 1 no turno e com o contador sem avanço contra o teto.
- Conferência separa o que passou, o que não passou e o que não pôde rodar, e diz o que o protegido sofreu.
- Conferência que quebrou critério sai como `backward` e nomeia o que o laço desfez.
- Turno que não escreveu nada não anuncia conferência.
- Um segundo `/loop` vivo no mesmo workspace é recusado com `loop_already_running`; outro workspace é outra árvore.
- A lista de loops de um workspace acha o loop que o bloqueia: de uma subpasta, em volta da árvore ou por um link.
- Lista de loops de um workspace que não pode ser lido é recusada com `workspace_invalid`, nunca respondida vazia.
- As rotas de loop recusam com o código que diz o que houve: `workspace_invalid`, `invalid_input`, `loop_not_found`, `loop_not_awaiting_review`.
- `/loops/events` abre com todos os loops e segue cada mudança até o fim do loop.
- Sessão aberta por um loop carrega `loop_id` desde o `session.created`; sessão aberta por um cliente não carrega.
- O cliente Go alcança toda rota de loop por um socket de verdade.
- Turno de loop num contexto já cancelado não é submetido, e um cancelado depois de submetido interrompe a sessão.
- O fluxo de loops não perde mudança entre o retrato e a inscrição.
- Workspace de loop é pasta que existe, lida através dos links, e não fica dentro nem em volta da árvore de um loop vivo.
- Daemon que está encerrando não começa loop.
- Id de loop que não pôde ser sorteado é erro, nunca um id de zeros.
- Inscrito lento no fluxo de loops é largado, e isso é dito no log.
- A sobreposição de árvores de loop vale também na raiz `/`.

## 10. Changelog

- [202608081250 — Ferramenta `plan`](../tool-suite/changelog/202608081250-ferramenta-plan.md)
- [202608181900 — Continuar mostra o que carrega](changelog/202608181900-continuar-mostra-o-que-carrega.md)
- [202608250100 — A sessão se descreve depois de a conversa entrar](changelog/202608250100-a-sessao-se-descreve-depois.md)
- [202608251200 — O modo viaja pelo log](changelog/202608251200-o-modo-viaja-pelo-log.md)
- [202609161500 — O resume carrega o pacote, não só o nome](changelog/202609161500-o-resume-carrega-o-pacote-nao-so-o-nome.md)
- [202609161700 — Um registro sem família cai pro default em vez de travar](changelog/202609161700-um-registro-sem-familia-cai-pro-default-em-vez-de-travar.md)
- [202609172000 — `Session` carrega a branch](changelog/202609172000-session-carrega-a-branch.md)
- [202609281513 — Uma linha, uma promessa](changelog/202609281513-uma-linha-uma-promessa.md)
- [202609281750 — Um lote volta inteiro, na ordem em que foi feito](changelog/202609281750-um-lote-volta-inteiro.md)
- [202609291356 — Conversa viva é nomeada pelo log](changelog/202609291356-conversa-viva-e-nomeada-pelo-log.md)
- [202609291401 — A pergunta carrega o prazo](changelog/202609291401-a-pergunta-carrega-o-prazo.md)
- [202609292355 — O socket é um por usuário](changelog/202609292355-o-socket-e-um-por-usuario.md)
- [202609302328 — Uma lista de conversas, vivas e gravadas](changelog/202609302328-uma-lista-de-conversas.md)
- [202610070001 — Os modelos que uma sessão pode pedir](changelog/202610070001-os-modelos-que-uma-sessao-pode-pedir.md)
- [202610080001 — A memória e as skills de um workspace](changelog/202610080001-a-memoria-e-as-skills-de-um-workspace.md)
- [202610131800 — Ler uma conversa gravada, sem carregá-la](changelog/202610131800-ler-uma-conversa-gravada.md)
- [202610131900 — O git de um workspace, como está agora](changelog/202610131900-o-git-de-um-workspace-como-esta-agora.md)
- [202610131930 — O id fica na pasta em toda porta](changelog/202610131930-o-id-fica-na-pasta-em-toda-porta.md)
- [202610132000 — Os comandos de um workspace](changelog/202610132000-os-comandos-de-um-workspace.md)
- [202610140900 — A assinatura que nunca viajou sai do fio](changelog/202610140900-a-assinatura-que-nunca-viajou.md)
- [202610141000 — A proposta escrita é anunciada](changelog/202610141000-a-proposta-escrita-e-anunciada.md)
- [202610141200 — O loop é um recurso do daemon](changelog/202610141200-o-loop-e-um-recurso-do-daemon.md)
- [202610141700 — O loop diz o que a pergunta e a proposta acharam](changelog/202610141700-o-loop-diz-o-que-achou.md)
- [202610141200 — Cada conferência dentro do turno é um evento](changelog/202610141200-cada-conferencia-e-um-evento.md)
- [202610151200 — Um turno carrega documentos](changelog/202610151200-um-turno-carrega-documentos.md)
- [202610151300 — O PR de uma branch, lido e aberto pelo `gh`](changelog/202610151300-o-pr-de-uma-branch.md)
- [202610161200 — A proposta anunciada leva as anteriores](changelog/202610161200-a-proposta-leva-as-anteriores.md)
- [202610161400 — Pedido ilegível é erro de quem pediu](changelog/202610161400-pedido-ilegivel-e-erro-de-quem-pediu.md)
- [202610162300 — A recusa do modelo é dita](../provider-adapter/changelog/202610162300-a-recusa-do-modelo-e-dita.md)
- [202610171900 — Uma sessão pode ter mãe](changelog/202610171900-uma-sessao-pode-ter-mae.md)
- [202610172300 — A sessão gravada reabre sob o próprio id](../orchestration/changelog/202610172300-a-sessao-gravada-reabre-sob-o-proprio-id.md)
- [202610181900 — O fluxo lê o registro como a reposição](changelog/202610181900-o-fluxo-le-o-registro.md)
- [202612222030 — Um passo obrigatório](../agent-loop/changelog/202612222030-um-passo-obrigatorio.md)
