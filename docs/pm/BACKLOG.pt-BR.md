# Backlog do dcode — v0

Estados: `todo`, `doing`, `review`, `done`, `blocked`. Uma tarefa por branch e
por PR. Cada tarefa cita a família de spec que manda e o recorte da v0.

| ID | Tarefa | Família | Depende de | Estado |
|---|---|---|---|---|
| T00 | Esqueleto do repositório | — | — | done |
| T01 | Vocabulário de eventos e log append-only | client-server-protocol | T00 | done |
| T02 | Daemon: sessão, turno e SSE no socket unix | client-server-protocol | T01 | done |
| T03 | Provedor: um transporte, uma família | provider-adapter | T00, D1 | done |
| T04 | Ferramentas: read, write, edit, bash | tool-suite | T00 | done |
| T05 | `Assemble` puro do contexto | context-engine | T01 | done |
| T06 | Piso do prompt de sistema | behavior-definition | T05 | done |
| T07 | Laço do agente | agent-loop | T02, T03, T04, T06 | done |
| T08 | Configuração: modelo e credencial | configuration | T03 | done |
| T09 | TUI mínima | client-tui | T02 | done |
| T10 | Medição de uso | usage-measurement | T07, T09 | doing |
| T11 | Aceite da v0 | — | T07 a T10 | todo |
| T12 | Sandbox e política | sandbox-policy | T11 | todo |

## Critérios de aceite

### T00 — Esqueleto do repositório
- `go.mod` com módulo `github.com/aguinelo/dcode` e o Go estável mais novo, fixado.
- `Makefile` com `build`, `test` (com `-race`) e `check` (vet, testes, formatação).
- `cmd/dcode` compila e imprime a versão. Layout `internal/` como na v1.

### T01 — Eventos e log
- Tipos de evento com os nomes da `.p` do protocolo; só os que a v0 usa.
- Log por sessão em arquivo, append-only, com ID ordenável no tempo.
- Reabrir o log reconstrói a sessão: teste dourado de ida e volta.

### T02 — Daemon
- Criar sessão, enviar turno e assinar eventos por SSE, tudo no socket unix.
- Dois clientes na mesma sessão recebem os mesmos eventos, na mesma ordem.
- Testável com `curl --unix-socket`; o comando vai na descrição do PR.

### T03 — Provedor
- Interface transporte × família, com uma implementação de cada.
- Streaming de texto e de chamadas de ferramenta; uso de tokens devolvido.
- Erro do provedor vira evento visível, nunca silêncio. Testes com servidor falso.

### T04 — Ferramentas
- As quatro ferramentas pela interface da `.p`, com rastreamento de arquivos lidos.
- `edit` recusa arquivo não lido e correspondência ambígua, com erro que ensina o próximo passo.
- `bash` com timeout e saída truncada. Sem sandbox ainda: ver guarda de escopo no `AGENTS.md`.

### T05 — Assemble
- Função pura do estado da sessão para a lista de mensagens. Sem compactação.
- Testes dourados: mesmo log, mesmo contexto, byte a byte.

### T06 — Piso do prompt
- O piso mínimo da doutrina, em inglês, montado pelo `Assemble`.
- Nenhuma regra que caiba em código vai para o prompt.

### T07 — Laço
- Modelo, ferramenta, observação, até o modelo parar ou o teto de rodadas.
- Cada passo emite evento. Cancelar um turno encerra limpo.
- Teste de ponta a ponta com provedor falso: tarefa de duas ferramentas.

### T08 — Configuração
- Modelo lido de arquivo e de variável de ambiente. Credencial só de `DCODE_API_KEY`; no arquivo, a partida falha (RN-3 da spec).
- Credencial ausente falha na partida, com mensagem que diz o que configurar.

### T09 — TUI mínima
- Caixa de entrada, resposta em streaming, uma linha por chamada de ferramenta.
- Conecta ao daemon, cria ou retoma sessão. Nada além disso.

### T10 — Medição de uso
- Família `usage-measurement`, aprovada pelo Aguinelo em 22/12/2026.
- Evento de uso por turno (tokens, custo, duração). Veredito ao fim da tarefa. `/note`.
- `dcode stats` resume uma sessão e um período.

### T11 — Aceite da v0
- Roteiro: [`ACEITE-v0.pt-BR.md`](ACEITE-v0.pt-BR.md). Depende da chave do Aguinelo.
- Pela TUI, o dcode faz uma mudança real neste repositório, com testes verdes.
- Fechar e reabrir retoma a sessão. A trilha mostra tokens, custo e veredito.
- A partir daqui, o desenvolvimento do dcode passa a usar o próprio dcode.

### T12 — Sandbox
- Reescrever sandbox e política a partir da spec, sem copiar código da v1.
- Testes de fuga: escrita fora da área permitida e acesso à rede são barrados de verdade, em cada sistema.
- Seatbelt no macOS, bubblewrap e Landlock no Linux; sandbox e aprovação como eixos separados.
- Só depois desta tarefa o dcode roda em outros projetos.
