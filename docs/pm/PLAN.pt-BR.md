# Plano do dcode

Reinício do dcode (v2). Mesmas specs da v1, código novo e mínimo, crescendo pelo uso
diário e medido desde o primeiro dia. Decidido por Aguinelo em 21/12/2026.

## Objetivo da v0

Um harness que já serve para desenvolver: pela TUI, pedir uma mudança neste
repositório, ver as ferramentas rodando, ter os testes verdes e retomar a
sessão depois de fechar. O primeiro projeto real do dcode é o próprio
dcode.

## O que entra na v0

| Ordem | Família de spec | Recorte |
|---|---|---|
| 1 | client-server-protocol | Sessão, turno, eventos por SSE no socket unix, log append-only |
| 2 | provider-adapter | Um transporte, uma família de modelo |
| 3 | tool-suite | read, write, edit, bash |
| 4 | context-engine | `Assemble` puro, sem compactação |
| 5 | behavior-definition | Piso do prompt de sistema |
| 6 | agent-loop | Laço com teto de rodadas |
| 7 | configuration | Modelo e credencial |
| 8 | client-tui | Entrada, streaming, linhas de ferramenta, retomar sessão |
| 9 | (nova) medição de uso | Tokens e custo por turno, veredito, nota de atrito |

## Stack

Decidida por Aguinelo em 21/12/2026.

| Parte | Escolha |
|---|---|
| Linguagem | Go 1.27.5, fixado no `go.mod`; sem cgo, biblioteca padrão primeiro |
| TUI | Bubble Tea v2 (`charm.land/bubbletea/v2`), v2.4.1 em 21/12/2026. Entra no `go.mod` com a T09 |
| Estilo e componentes da TUI | Lip Gloss v2 e Bubbles v2, quando a tela pedir |
| Daemon e cliente | HTTP/1.1, JSON e SSE em socket unix |
| Sessão em disco | Um JSONL por sessão, ID em ULID |
| Configuração | TOML |

Versão nova entra quando for estável: nada de `rc` ou `beta`.

## Logo depois da v0

- **Comportamento** (T13 a T15): instruções carregadas pelo harness, memória
  persistente e fluxo de trabalho. Antes do sandbox por decisão do Aguinelo em
  22/12/2026, como exceção à regra 1 de crescimento.
- **sandbox-policy**, reescrita a partir da spec. Só depois dela o dcode roda em
  outros projetos.

## Fora até uma falha contada pedir

failure-feedback, done-qualifier, loop-command, recoverable-cycle,
working-defaults, task-ledger, delegated-writing,
orchestration, distribution, cliente desktop.

## Regra de crescimento

1. Nenhum recurso entra sem um modo de falha contado por trás.
2. Todo recurso entra com chave de liga/desliga, para medir antes e depois.
3. Contratos de comportamento nascem de falhas reais, não de uma lista.

## Medição

- **Trilha:** o log de eventos da sessão já é a trilha. Acrescentar tokens e
  custo por turno.
- **Veredito:** ao fim da tarefa, uma tecla: resolveu, resolveu com correção,
  abandonou.
- **Nota de atrito:** `/note <texto>` a cada intervenção humana.
- **Revisão semanal:** ler as trilhas, agrupar as notas em modos de falha,
  contar. O topo da lista decide a próxima tarefa do backlog.
- **Conjunto fixo:** de 10 a 20 tarefas reais, rodadas de novo a cada versão,
  para comparar versões. Uso diário descobre falhas; não prova melhora.

## Papéis

- **Aguinelo:** dono do produto. Decide escopo e aprova mudança de spec.
- **PM (Claude, sessão de consultoria):** mantém este plano e o backlog, corta
  as tarefas, revisa cada PR contra a spec e os critérios de aceite.
- **Agente de desenvolvimento:** executa uma tarefa por vez, conforme `AGENTS.md`.

## Decisões em aberto

| # | Decisão | Padrão assumido |
|---|---|---|
| D1 | Provedor e modelo da v0 | **Claude**, pelo formato da Anthropic (22/12/2026) |
| D2 | Remoto no GitHub (repositório novo ou o mesmo da v1) | `aguinelo/dcode`, zerado e publicado com a v2 (22/12/2026) |
| D3 | Quem é o agente de desenvolvimento | Uma sessão do Claude Code nesta pasta |
| D4 | Permissão até o sandbox (T12) | Lê e edita sozinho, só dentro do projeto; pergunta antes de **cada comando** (22/12/2026) |
| D5 | Merge durante um loop | Um por tarefa na `main` local, sem push, depois de testes e revisão; o Aguinelo confere na abertura do loop seguinte (22/12/2026) |

## Origem das specs

Copiadas de `aguinelo/dcode`, branch `main`, commit registrado em
`docs/pm/.specs-from`. O repositório foi zerado em 22/12/2026 e contém só a reescrita.
