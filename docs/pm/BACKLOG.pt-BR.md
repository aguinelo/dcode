# Backlog do dcode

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
| T10 | Medição de uso | usage-measurement | T07, T09 | done |
| T11 | Aceite da v0 | — | T07 a T10 | done |
| T12 | Sandbox e política | sandbox-policy | T15 | review |
| T13 | Instruções carregadas pelo harness | behavior-definition, configuration | T11 | review |
| T14 | Memória persistente | learned-memory | T13 | review |
| T15 | Fluxo de trabalho | agent-loop, behavior-definition | T14 | review |
| T16 | Instalação remota e README | distribution | T10 | done |
| T17 | Gate local | distribution | T16 | review |
| T18 | Correções da primeira medição | provider-adapter, client-tui | T12 | review |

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
- **Loop 1, macOS, pronto:** a tabela de decisão, as regras de atenção, o Seatbelt com
  testes que tentam escapar, e a pergunta que diz o que está sendo liberado. O trabalho
  no projeto, com a verificação obrigatória, roda sem perguntar.
- **Loop 2, pronto:** o bubblewrap no Linux, com os mesmos testes de fuga do macOS; os
  modos `plan`, `assist` e `auto`, com `/mode` e `shift+tab`; e a liberação para outros
  projetos. Sem Landlock: o bubblewrap sozinho passou nos testes.
- **Provado em 23/12/2026:** três tarefas em dois projetos fora deste, com o Claude de
  verdade e sem nenhuma pergunta. **Falta provar:** um Ubuntu com AppArmor.
- **Fora do recorte:** trava de administrador e concessões que duram mais que uma chamada.

### T13 — Instruções
- O harness lê os arquivos de instrução ao criar a sessão e os põe no prompt, com
  a origem de cada um. O pedido "leia o AGENTS.md" sai da doutrina.
- Ordem e precedência da `configuration` §4: do usuário, do projeto, do diretório.
- Nenhuma instrução afrouxa a seção de segurança nem a de fronteira.
- Uma sessão usa do começo ao fim as instruções com que nasceu.
- Arquivo ausente é silêncio; arquivo que existe e não dá para ler é erro visível.
- `CLAUDE.md` também é lido, abaixo do `AGENTS.md`. Decisão do Aguinelo em 22/12/2026.
- **Fora do recorte:** arquivo de subpasta (precisa do canal de lembretes) e detectar
  instrução que tenta afrouxar a segurança; quem segura é a política.

### T14 — Memória persistente
- Ferramenta `remember`, que acrescenta em `.dcode/memory.md`, com tipo, data e commit.
- Tipos fechados: `gotcha`, `decision`, `convention`. Outro tipo é recusado com erro
  que nomeia os três.
- Entra no prompt pelo caminho da T13, abaixo de tudo que uma pessoa escreveu.
- Tem limite de entradas, e o corte é dito.
- Teste de ponta a ponta: uma sessão anota, a seguinte já sabe.
- **Fora do recorte:** o lembrete para anotar, o endpoint da memória e a medição de
  quando o modelo anota.

### T15 — Fluxo de trabalho
- Recorte aprovado pelo Aguinelo em 22/12/2026: **um** passo obrigatório. Quem mudou
  arquivos não encerra sem rodar a verificação do projeto (RN-9, RN-10 e RN-13).
- Verificação que falha volta ao modelo com a saída. Parado o progresso, o turno
  encerra dizendo que falhou, nunca que terminou.
- O comando vem da configuração da pessoa. Sem comando, o dcode avisa que nada foi
  verificado. Conversa que só leu não roda nada.
- Quem cobra é o laço, não o prompt. Dá para desligar.
- Até o sandbox, a verificação pede permissão como qualquer comando.
- **Fora do recorte:** `done.toml` e mais de um critério, caminhos protegidos, desfazer
  ciclo que piorou, `/init`, e a medição dos contratos comportamentais.

### T16 — Instalação remota e README
- Pedida pelo Aguinelo em 22/12/2026. Entra fora da ordem, antes de o repositório ser publicado.
- `install.sh` segue o contrato da `distribution` `.p` §3: SHA-256 sempre, digest
  fixado ou assinatura contra release trocado, e aviso quando nenhum dos dois cobriu.
- Falha em qualquer passo não deixa resíduo e não mexe no binário que já estava lá.
- Uma tag `v*` confere a prova do gate, constrói, assina, publica e fixa o instalador na `main`.
- README em inglês e em português, só com o que o dcode faz hoje, e com os limites à vista.
- **Fora do recorte:** `dcode update`, aviso de versão, fórmula do Homebrew e
  `DCODE_SKIP_VERIFY`. O release confere a prova do gate do commit da tag (T17).
- **Spec a mudar, com o aceite do Aguinelo:** o cosign 3 assina num arquivo só,
  `checksums.txt.sigstore.json`; o `.sig` e o `.pem` da `.p` §2 estão obsoletos nele.

### T17 — Gate local
- Pedida pelo Aguinelo em 22/12/2026: todo CI roda na máquina de quem envia, e o GitHub
  só confere a prova.
- O push roda, no commit enviado e não na pasta, o `make check` no macOS e no Linux e a
  busca de segredos. Falhou, não envia e não grava prova.
- A prova fica em `refs/gate/<commit>`, presa ao commit e aos arquivos dele, e vai antes
  do commit.
- O GitHub reprova commit sem prova, com prova de outro commit ou com verificação que
  faltou ou falhou. O release passa pela mesma conferência.
- **Limite conhecido:** a prova vem de quem tem acesso de escrita. Ela mostra que o gate
  rodou, e não resiste a quem quiser forjar.

### T18 — Correções da primeira medição
- Pedida pelo Aguinelo em 23/12/2026, depois das três tarefas medidas fora deste repositório.
- Quando o provedor não aceita o workspace, o erro diz qual é, em que arquivo ou variável
  foi definido, e o que fazer. Antes, só repassava um 404 com um id que ninguém digitou.
- O rodapé mostra a pasta do projeto, ao lado do modo e do modelo. Um pedido foi parar no
  projeto errado porque a tela não dizia em qual estava. Em tela estreita, as teclas cedem
  o lugar primeiro, e depois a pasta.
