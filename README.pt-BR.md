<h1 align="center">dcode</h1>

<p align="center"><strong>Agente de IA open source para programar no terminal, com o custo de cada tarefa medido.</strong></p>

<p align="center">
  <a href="go.mod"><img alt="Versão do Go" src="https://img.shields.io/github/go-mod/go-version/aguinelo/dcode"></a>
  <a href="LICENSE"><img alt="Licença: MIT" src="https://img.shields.io/github/license/aguinelo/dcode"></a>
</p>

<p align="center"><a href="README.md">English</a> | Português</p>

O dcode é um agente de IA para programar, open source (MIT) e escrito em Go, que roda no seu terminal. Ele lê o seu código, edita arquivos, roda comandos, testes e Git, e resolve tarefas de vários passos a partir de um pedido em linguagem comum. Os comandos rodam num sandbox: o trabalho dentro do projeto segue sem interromper você, e sair dele precisa do seu sim. Cada conversa registra quanto usou em tokens e em dólar.

<p align="center"><a href="#instalar"><b>Instalar</b></a> &nbsp;|&nbsp; <a href="#destaques"><b>Destaques</b></a> &nbsp;|&nbsp; <a href="#como-funciona-um-turno"><b>Como funciona</b></a> &nbsp;|&nbsp; <a href="#roadmap"><b>Roadmap</b></a></p>

<p align="center"><img src="docs/assets/screen-approval.svg" width="820" alt="O dcode num terminal. Ele leu e editou total.py e agora pergunta se pode rodar um comando Python."></p>

<p align="center"><sub>A tela real, em inglês, gravada contra um servidor de teste que faz o papel do modelo.</sub></p>

## Destaques

- **Custo por tarefa:** tokens e custo estimado em dólar de cada conversa, ao lado do resultado que você marcou: resolveu, resolveu com correção ou abandonou. O `dcode stats --days 7` [soma a semana](#custo-e-uso).
- **Você decide o que sai do projeto:** o trabalho dentro dele roda num sandbox, sem interromper você. Rede, arquivos de fora e segredos esperam o seu sim e, sem resposta em dois minutos, vale como não. [Três modos](#modos) dizem até onde ele vai: só ler, trabalhar no projeto ou sem limite.
- **Só termina depois de verificar:** se mudou arquivos, o agente não encerra sem rodar o [comando que verifica o projeto](#a-verificação-obrigatória). Quem cobra é o programa. Se falhar, ele volta a corrigir ou diz que falhou.
- **Edição protegida:** o agente só edita um arquivo que já leu. Se você mudou o arquivo enquanto isso, a edição é recusada até ele ler a sua versão.
- **Rápido e leve:** abre em 29 ms e usa 13 MB de memória, [menos que Claude Code, Codex e OpenCode](#comparação). É um executável só, com download de 4 MB, sem Node, Python ou Docker.
- **Prompt enxuto:** o prompt de sistema do dcode tem menos de 350 palavras, e o histórico é montado para aproveitar o cache do provedor, que cobra menos pelo que o modelo já leu.
- **Sessões que continuam:** feche o terminal e retome a conversa depois, de onde ela parou.
- **Privado:** o dcode fala direto com a API do modelo, com a sua chave. Não tem servidor no meio nem telemetria, e as conversas ficam na sua máquina.
- **Aberto a outros clientes:** o agente roda como um serviço local com API HTTP, e a tela do terminal é um dos clientes possíveis.
- **Preço:** gratuito. Você paga só o uso da API do modelo.

Funciona no macOS e no Linux, com os modelos Claude, e tem interface em português do Brasil e em inglês.

## Comparação

| | dcode | Claude Code | Codex | OpenCode |
|---|---:|---:|---:|---:|
| Memória parado | **13 MB** | 41 MB | 94 MB | 299 MB |
| Tempo para abrir | **29 ms** | 68 ms | 45 ms | 243 ms |
| Tamanho do executável | **10 MB** | 324 MB | 285 MB | 224 MB |

Medido em 2026-12-22 num Apple M5, com o Claude Code 2.1.355, o Codex 0.179.0 e o OpenCode 2.6.7, numa conversa vazia e sem chamar modelo. Os números falam de leveza, não da qualidade do código, e os outros três têm mais recursos. [Método, script e dados](docs/benchmarks/2026-12-22-terminal-agents.md), em inglês.

## O que dá para pedir

```text
o total do carrinho está errado, descobre por quê e corrige
cria um endpoint para exportar os pedidos em CSV, com testes
esse teste falha às vezes no CI, acha a causa
me explica como funciona o login neste projeto
```

## Conteúdo

- [Instalar](#instalar)
- [Primeira conversa](#primeira-conversa)
- [Comandos e teclas](#comandos-e-teclas)
- [Modos](#modos)
- [Como funciona um turno](#como-funciona-um-turno)
- [Segurança e privacidade](#segurança-e-privacidade)
- [Custo e uso](#custo-e-uso)
- [Configuração](#configuração)
- [Arquitetura](#arquitetura)
- [Desenvolvimento](#desenvolvimento)
- [Roadmap](#roadmap)

## Instalar

> [!WARNING]
> O dcode edita arquivos e roda comandos dentro do diretório que você abriu sem perguntar, então deixe o seu trabalho já commitado.

O macOS não precisa de mais nada. No Linux, o sandbox é o [bubblewrap](https://github.com/containers/bubblewrap), do pacote de mesmo nome: `apt install bubblewrap`, `dnf install bubblewrap` ou `pacman -S bubblewrap`. Sem ele, o dcode diz o que falta e não abre.

```sh
curl -fsSL https://raw.githubusercontent.com/aguinelo/dcode/main/install.sh | sh
```

Isso põe o `dcode` em `~/.local/bin`, sem `sudo`. Funciona no macOS e no Linux, em Intel/AMD (`amd64`) e ARM (`arm64`).

O script compara o SHA-256 do que baixou com os checksums do release e para se forem diferentes. Ele também tenta descobrir se o release inteiro foi trocado, usando digests escritos no próprio script ou, se você tiver o `cosign` 3, a assinatura do release. Quando nenhum dos dois é possível, ele diz isso na última linha.

Para escolher a versão ou o diretório:

```sh
curl -fsSL https://raw.githubusercontent.com/aguinelo/dcode/main/install.sh | DCODE_VERSION=v1.2.3 DCODE_INSTALL_DIR=~/bin sh
```

<details open>
<summary>Outros jeitos de instalar</summary>

**Na mão.** Baixe o arquivo do seu sistema e o `checksums.txt` na [página de releases](https://github.com/aguinelo/dcode/releases), confira um contra o outro e ponha o binário `dcode` em algum lugar do seu `PATH`.

<a id="do-codigo-fonte"></a>**Do código-fonte**, com a versão do Go que está no [`go.mod`](go.mod):

```sh
git clone https://github.com/aguinelo/dcode
cd dcode
make build
./bin/dcode --version
```

</details>

Para atualizar, rode o comando de instalação de novo. O dcode nunca se atualiza sozinho. Para desinstalar, apague o binário; as suas conversas ficam no [diretório de estado](#onde-ficam-as-coisas) até você apagar também.

## Primeira conversa

Você precisa de uma chave da API da Claude, criada em [platform.claude.com](https://platform.claude.com). O uso da API é cobrado nessa conta.

```sh
export DCODE_API_KEY=...
cd seu-projeto
dcode
```

Escreva o que você quer e aperte <kbd>Enter</kbd>. Quando algo precisa da sua permissão, o dcode mostra o comando inteiro, ou o arquivo, e diz o que você estaria liberando: <kbd>a</kbd> permite e <kbd>d</kbd> nega.

Para conhecer a tela sem chave e sem custo, rode `dcode --scripted`. É a mesma tela, respondida por um roteiro fixo.

Se a sua chave não pertence a nenhum workspace, a API pede também o id de um. Ponha em `DCODE_ANTHROPIC_WORKSPACE`.

## Comandos e teclas

| Comando | O que faz |
|---|---|
| `dcode` | Começa uma conversa no diretório atual |
| `dcode -c`, `--continue` | Continua a última conversa deste diretório |
| `dcode -r`, `--resume` | Deixa você escolher uma conversa |
| `dcode --scripted` | Responde com um roteiro fixo em vez de um modelo |
| `dcode stats` | Diz quanto a última conversa usou e custou |
| `dcode stats <id>` | A mesma coisa, para uma conversa |
| `dcode stats --days 7` | Soma as conversas dos últimos dias |
| `dcode serve` | Roda só o daemon, para outros clientes |
| `dcode --version` | Diz qual build é este |

| Tecla | Na tela |
|---|---|
| <kbd>Enter</kbd> | Envia a mensagem. No meio de um turno, ela espera na fila |
| <kbd>Shift</kbd>+<kbd>Enter</kbd>, <kbd>Alt</kbd>+<kbd>Enter</kbd> ou <kbd>Ctrl</kbd>+<kbd>J</kbd> | Quebra a linha |
| <kbd>Ctrl</kbd>+<kbd>C</kbd> | Interrompe o turno. Sem turno, limpa a linha; de novo, sai |
| <kbd>Tab</kbd> | Abre e fecha a saída das ferramentas |
| <kbd>Shift</kbd>+<kbd>Tab</kbd> | Passa para o próximo [modo](#modos) |
| <kbd>Ctrl</kbd>+<kbd>R</kbd> | Escolhe outra conversa |
| <kbd>Esc</kbd> | Traz a mensagem da fila de volta para a linha |
| <kbd>PgUp</kbd>, <kbd>PgDn</kbd>, <kbd>Home</kbd>, <kbd>End</kbd> | Andam pela conversa |
| <kbd>?</kbd> | Mostra as teclas |
| <kbd>Ctrl</kbd>+<kbd>D</kbd> | Sai. A conversa fica gravada |

| Na linha de mensagem | O que faz |
|---|---|
| `/note <texto>` | Grava uma nota para você. O modelo não lê |
| `/verdict` | Diz como a conversa terminou, ou muda o que foi dito |
| `/mode`, `/mode plan` | Mostra ou troca o [modo](#modos) |
| `/lang pt-BR`, `/lang en` | Troca o idioma da interface |

Digite `/` para ver os comandos: <kbd>Tab</kbd> completa e <kbd>Enter</kbd> usa. Os nomes são em inglês em qualquer idioma da interface. Um comando que não existe fica na linha, com um aviso, e não vai para o modelo.

## Modos

O modo diz o que o dcode pode fazer nesta conversa. Ele fica sempre na tela, ao lado do modelo e da pasta do projeto.

| Modo | Arquivos | Comandos | Pergunta a você |
|---|---|---|---|
| `plan` | Só lê | Num sandbox que não escreve em lugar nenhum, sem rede | Nunca: o que não é leitura é recusado |
| `assist` | Muda o projeto | Num sandbox que só escreve no projeto | Para usar a rede, sair do projeto ou mexer em segredos e no git |
| `auto` | Muda qualquer arquivo | Sem sandbox e com rede | Só sobre o que destrói ou publica, e sobre segredos e git do projeto |

A conversa começa em `assist`. Troque com <kbd>Shift</kbd>+<kbd>Tab</kbd> ou com `/mode`, até no meio de um turno: o que está rodando continua como começou, e a próxima ação já segue o modo novo. No `auto`, um comando pode fazer tudo que o seu usuário pode, então use onde um erro custa pouco, como numa máquina descartável.

## Como funciona um turno

O turno começa na sua mensagem e acaba quando o modelo responde sem pedir ferramenta. No meio pode haver várias chamadas ao modelo.

```mermaid
flowchart TD
    voce([Você pede uma mudança]) --> log[(Log da sessão)]
    log --> monta[Monta o contexto a partir do log]
    monta --> modelo[Chama o modelo]
    modelo --> quer{Ele quer uma ferramenta?}
    quer -- não --> fim([Resposta na tela])
    quer -- sim --> politica{O que diz a política?}
    politica -- "trabalho dentro do projeto" --> roda[Roda a ferramenta, comandos no sandbox]
    politica -- "rede, arquivo de fora, .git, .env, ou comando que destrói" --> pergunta{Você permite?}
    pergunta -- sim --> roda
    pergunta -- "não, ou passam dois minutos" --> nega[Recusa e diz por quê]
    roda --> resultado[O resultado vai para o log]
    nega --> resultado
    resultado --> log
```

A recusa volta para o modelo como resultado, com o motivo, para ele poder tentar outra coisa. O turno também para quando você interrompe, quando o modelo fica repetindo a mesma chamada ou depois de 50 rodadas. Nesse último caso, mande continuar se quiser que ele siga.

O log só cresce, e o contexto de cada chamada é montado a partir dele. Por isso o começo da conversa tem sempre os mesmos bytes, o que deixa o provedor reaproveitar o cache e cobrar menos pelo que já leu.

## Segurança e privacidade

O que o dcode garante no código, diga o modelo o que disser:

- Quem segura cada comando é o próprio sistema, pelo Seatbelt no macOS e pelo bubblewrap no Linux. No `assist`, o [modo](#modos) padrão, o comando só escreve no projeto, em diretórios temporários e nos caches de ferramentas como Go e npm. Ele não tem rede, a não ser para servidores da sua própria máquina, no macOS, ou para os que o próprio comando sobe, no Linux.
- No sandbox, um comando não escreve os hooks nem as configurações do git, que rodariam depois, fora dele. Também não lê os lugares onde credenciais costumam ficar, como `~/.aws` e `~/.ssh`, nem o ambiente de outros programas.
- O dcode pergunta antes de um comando usar a rede ou sair do sandbox, antes de ler ou mudar um arquivo fora do projeto e antes de mexer em `.env`, chaves, arquivos de lock, `.git` e `.dcode`. Pergunta também sobre comandos que destroem ou publicam, como `rm -rf`, `git push --force` e `npm publish`.
- Um sim vale para uma chamada. Não existe "permitir sempre".
- Se o sandbox não puder ser usado na sua máquina, o dcode diz o motivo e não abre a conversa.
- A `DCODE_API_KEY` é retirada do ambiente de cada comando. O resto do seu ambiente vai junto.
- A chave vem só do ambiente. O dcode nunca grava a chave em disco e recusa a chave no arquivo de configuração.
- Arquivo de configuração dentro de um projeto não é lido, então um repositório não consegue escolher para onde a sua chave vai.

O sandbox tem limites. Um comando pode ler a maior parte dos seus arquivos, inclusive o `.env` do projeto, e o que ele imprime vai para o modelo. No macOS, ele alcança servidores da sua própria máquina, como um banco de dados local. Perguntar sobre comandos destrutivos é atenção, e não barreira: dá para escrever a mesma coisa de outro jeito.

No Linux há mais três coisas para saber:

- Cada comando recebe um `/tmp` vazio, que some quando ele termina. O `/var/tmp` fica.
- Um repositório git novo, criado por um comando onde não havia nenhum, só é posto de lado depois que o comando termina: o `.git` dele vira `.git.held`, e o modelo é avisado.
- O Ubuntu 24.04 e os mais novos barram o bubblewrap por padrão. O dcode mostra os comandos que liberam.

Sai da sua máquina o que o modelo precisa: as suas mensagens, o conteúdo dos arquivos que ele lê e a saída dos comandos que ele roda, tudo para a API que você configurou. O dcode não tem telemetria e não procura versão nova.

As conversas, com esse mesmo conteúdo, ficam no seu disco sem criptografia. Se um arquivo ou um comando mostrar um segredo, ele vai estar no log também.

Achou um problema de segurança? Não escreva os detalhes em público. [Abra uma issue](https://github.com/aguinelo/dcode/issues) pedindo só um jeito privado de mandar.

## Custo e uso

```text
$ dcode stats
the total of the cart is wrong, find out why
01MAF4V4AHEW093CMGWCRHKDC8

Modelo      claude-opus-5-6
Turnos      1 em 3 s
Chamadas    3
Tokens      27 de entrada, 60 de saída, 0 lidos do cache, 0 gravados no cache
Custo       US$ 0,0013
Veredito    resolveu

Preços de 22/12/2026.
```

Estes números são do servidor de teste da imagem lá de cima; uma tarefa real usa muito mais tokens. O custo é uma estimativa, feita com uma tabela de preços que vem no dcode e tem a data na última linha. Quem manda é a fatura do provedor.

O veredito é seu: resolveu, resolveu com correção ou abandonou. O dcode pergunta quando você sai de uma conversa que mudou arquivos. Junto com as suas notas, ele mostra onde o agente acerta e onde falha no seu projeto.

## Configuração

Tudo tem um padrão, menos a chave. O arquivo é o `config.toml`:

```toml
[model]
name = "claude-opus-5-6"
# anthropic_workspace = "..."

[ui]
lang = "pt-BR"

[behavior]
instructions_enabled = true

[memory]
enabled = true
max_entries = 40

[sandbox]
mode = "workspace-write"
approval_policy = "on-request"

[verify]
command = "make check"

[done]
enabled = true
```

Variável de ambiente ganha do arquivo.

| Variável | No arquivo | O que define |
|---|---|---|
| `DCODE_API_KEY` | nunca | A chave do modelo |
| `DCODE_MODEL` | `model.name` | O modelo. O padrão é `claude-opus-5-6` |
| `DCODE_BASE_URL` | `model.base_url` | Outro endereço para a API |
| `DCODE_ANTHROPIC_WORKSPACE` | `model.anthropic_workspace` | O workspace, para chave que não pertence a nenhum |
| `DCODE_LANG` | `ui.lang` | `pt-BR` ou `en`. O padrão é o idioma do seu sistema |
| `DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED` | `behavior.instructions_enabled` | `false` para de ler os [arquivos de instrução](#arquivos-de-instrução) |
| `DCODE_SANDBOX_MODE` | `sandbox.mode` | O que uma conversa nova pode fazer: `read-only`, `workspace-write` (o padrão) ou `full-access` |
| `DCODE_APPROVAL_POLICY` | `sandbox.approval_policy` | Quando o dcode pergunta: `untrusted` antes de cada mudança e comando, `on-request` (o padrão) para passar do limite, ou `never`, que recusa em vez de perguntar |
| `DCODE_SANDBOX_BACKEND` | `sandbox.backend` | `auto` (o padrão), `seatbelt`, `bubblewrap` ou `none`, que só vale com `full-access` |
| `DCODE_VERIFY_COMMAND` | `verify.command` | O comando que [verifica o projeto](#a-verificação-obrigatória) |
| `DCODE_DONE_ENABLED` | `done.enabled` | `false` deixa a tarefa terminar sem a verificação |
| `DCODE_MEMORY_ENABLED` | `memory.enabled` | `false` desliga a [memória](#memória): nada é lido nem anotado |
| `DCODE_MEMORY_MAX_ENTRIES` | `memory.max_entries` | Com quantas anotações uma conversa começa. O padrão é 40 |
| `DCODE_CONFIG_DIR` | | Onde fica o `config.toml` |
| `DCODE_STATE_DIR` | | Onde ficam as conversas |
| `DCODE_SOCKET` | | O socket unix do daemon |
| `NO_COLOR` | | Qualquer valor desliga as cores |
| `DCODE_ASCII` | | `1` desenha a tela sem caracteres especiais |

### Arquivos de instrução

O dcode lê `CLAUDE.md`, `AGENTS.md` e `DCODE.md` quando uma conversa começa, e entrega ao modelo com o nome de cada um. Primeiro ele olha na pasta de configuração, para o que você quer em todo projeto, e depois na pasta onde você abriu o dcode. Quando dois arquivos discordam, vale o último: o do projeto sobre o seu, e o `DCODE.md` sobre o `AGENTS.md` sobre o `CLAUDE.md`.

- A conversa fica com as instruções com que começou. Mudança no arquivo vale para a próxima.
- Nenhuma instrução muda o sandbox nem tira uma pergunta. Os dois são código, que não lê esses arquivos.
- Um arquivo que existe e não pode ser lido para o turno e diz por quê. O limite é de 64 KiB cada, e um link do projeto não pode levar para fora dele.
- Arquivos em subpastas não são carregados, e um `@arquivo` dentro do `CLAUDE.md` não é expandido.

### Memória

Quando o modelo descobre algo que não está escrito em lugar nenhum e que custaria tempo descobrir de novo, ele pode anotar com a ferramenta `remember`. A próxima conversa já começa sabendo.

As anotações ficam em `.dcode/memory.md`, dentro do projeto. É Markdown: revise no diff, mude ou apague o que quiser, e faça o commit se o time também deve ter.

```markdown
## gotcha: make test precisa de go generate antes
<!-- aprendido em 2026-12-22 · commit a2c6e69 -->

`make test` falha com `undefined: Summary.Rows` quando os arquivos gerados estão velhos.
```

- São três tipos: `gotcha` (armadilha), `decision` (decisão) e `convention` (convenção).
- O que uma pessoa escreveu num arquivo de instrução vem depois das anotações e vale mais que elas.
- O dcode só acrescenta no fim do arquivo. Nunca reescreve nem apaga uma anotação.
- Anotação feita num commit que não existe mais no repositório chega ao modelo marcada como duvidosa.
- Passando do limite ficam as mais novas, e o modelo é avisado de quantas ficaram de fora.

### A verificação obrigatória

Quando o dcode muda arquivos, ele não encerra a tarefa antes de rodar o comando que verifica o seu projeto. Quem cobra esse passo é o programa, então o modelo não consegue pular.

- Se a verificação falha, o modelo recebe a saída e volta a trabalhar.
- Se ela ainda falha depois de mais duas tentativas, a tarefa termina dizendo isso e mostrando a saída.
- Se ela passa, o resumo da tarefa diz `verificado`.
- Sem um comando definido, o dcode avisa que nada foi verificado.
- Uma conversa que só leu arquivos não roda nada.

A verificação roda no sandbox, sem perguntar. O arquivo de configuração é o mesmo para todos os projetos, então, quando cada um tem o seu comando, defina na hora de abrir o dcode:

```bash
DCODE_VERIFY_COMMAND="npm test" dcode
```

Mudança feita por um comando, e não pelas ferramentas de arquivo, só é percebida dentro de um repositório git.

### Onde ficam as coisas

| | macOS | Linux |
|---|---|---|
| Configuração | `~/Library/Application Support/dcode` | `~/.config/dcode` |
| Conversas e `daemon.log` | `~/.local/state/dcode` | `~/.local/state/dcode` |

`XDG_CONFIG_HOME` e `XDG_STATE_HOME` valem nos dois.

## Arquitetura

A tela e o agente são duas partes que conversam por HTTP num socket unix. Rodar `dcode` sobe as duas num processo só. Se já existe um daemon rodando, a tela usa esse. Para deixar várias janelas abertas, rode `dcode serve` antes: sem ele, o daemon mora na janela que abriu primeiro, e fechar essa janela desconecta as outras.

```mermaid
flowchart LR
    tui["Tela<br/>internal/tui"] -- "HTTP: mensagens, respostas" --> server["Daemon<br/>internal/server"]
    server -- "SSE: eventos" --> tui
    server --> session["Sessão e log<br/>internal/session"]
    session --> loop["Laço do agente<br/>internal/loop"]
    loop --> context["Contexto<br/>internal/contextengine"]
    loop --> policy["Política<br/>internal/policy"]
    loop --> tools["Ferramentas<br/>internal/tools"]
    loop --> provider["Provedor<br/>internal/provider"]
    provider --> api[("API do modelo")]
    session --> disk[("Um arquivo JSONL<br/>por conversa")]
```

| Pacote | O que guarda |
|---|---|
| `internal/protocol` | Os eventos e tipos que o daemon e os clientes dividem |
| `internal/session` | As conversas e os logs delas, que só crescem |
| `internal/loop` | O turno: pergunta ao modelo, roda o que ele pede, repete |
| `internal/contextengine` | Transforma um log no que o modelo lê, sempre com o mesmo resultado |
| `internal/behavior` | O prompt de sistema |
| `internal/policy` | Decide se uma chamada roda, pergunta ou é recusada |
| `internal/sandbox` | Roda cada comando de um jeito que o sistema o segura |
| `internal/tools` | `read`, `write`, `edit`, `bash` e `remember` |
| `internal/vcs` | O que o dcode pergunta ao git, sempre sem mudar nada |
| `internal/memory` | As anotações que passam de uma conversa para a outra |
| `internal/provider` | O transporte e a família do modelo |
| `internal/usage` | Tokens, custo, vereditos e notas |
| `internal/tui` | A interface de terminal, feita com [Bubble Tea](https://github.com/charmbracelet/bubbletea) |

As regras por trás de cada parte estão em [`docs/specs/architecture/`](docs/specs/architecture/). Algumas specs descrevem partes que ainda não existem no código.

## Desenvolvimento

```sh
make build    # bin/dcode
make check    # formatação, vet, testes com detector de corrida, piso de cobertura, build
```

O `make check` falha quando a cobertura de testes fica abaixo de 90%, no total ou em qualquer pacote fora de `cmd/`. O `make hooks`, uma vez em cada clone, faz o push rodar isso antes, no macOS e, com Docker, no Linux. O GitHub não roda testes: ele confere a prova que o push enviou em `refs/gate/<commit>`.

Antes de mudar alguma coisa, leia o [`AGENTS.md`](AGENTS.md). Ele tem as regras deste repositório para pessoas e agentes, e a primeira é a que mais importa: o trabalho começa numa tarefa do [backlog](docs/pm/BACKLOG.pt-BR.md). Se o que você quer não está lá, [abra uma issue](https://github.com/aguinelo/dcode/issues) para a gente conversar antes de você escrever o código.

## Roadmap

O dcode está no começo. O que vem a seguir, no [plano completo](docs/pm/ROADMAP.pt-BR.md), sai do uso em projetos de verdade: cada melhora responde a uma falha vista e medida.

Também não há compactação, então uma conversa muito longa acaba quando enche a janela do modelo. Windows não é suportado, e Claude é a única família de modelo.

Para uma dúvida, um bug ou um caso que faltou, [abra uma issue](https://github.com/aguinelo/dcode/issues). A saída do `dcode --version` ajuda, e o fim do `daemon.log` também; procure conteúdo privado nele antes de colar.

## Licença

[MIT](LICENSE)

Criado por [Aguinelo Koczkodai](https://github.com/aguinelo), do [codeplain.dev](https://codeplain.dev).
