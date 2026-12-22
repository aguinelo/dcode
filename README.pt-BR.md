<h1 align="center">dcode</h1>

<p align="center">Um harness de agente de código para o terminal, escrito em Go por Aguinelo Koczkodai.</p>

<p align="center">
  <a href="https://github.com/aguinelo/dcode/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/aguinelo/dcode/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/aguinelo/dcode/releases/latest"><img alt="Última versão" src="https://img.shields.io/github/v/release/aguinelo/dcode"></a>
  <a href="go.mod"><img alt="Versão do Go" src="https://img.shields.io/github/go-mod/go-version/aguinelo/dcode"></a>
  <a href="LICENSE"><img alt="Licença: MIT" src="https://img.shields.io/github/license/aguinelo/dcode"></a>
</p>

<p align="center"><a href="README.md">English</a> | Português</p>

O dcode é o agente de código que eu estou construindo em público, para o meu próprio uso. Você pede uma mudança em português mesmo, e ele lê os arquivos, edita e roda os comandos até terminar. O modelo por baixo é um que qualquer um pode contratar. O meu trabalho aqui é no *harness*, a parte em volta dele: no que ele pode mexer, o que ele lê antes de responder, quando ele para e quanto custou.

<p align="center"><img src="docs/assets/screen-approval.svg" width="820" alt="O dcode num terminal. Ele leu e editou total.py e agora pergunta se pode rodar um comando Python."></p>

<p align="center"><sub>A tela real, em inglês, gravada contra um servidor de teste que faz o papel do modelo.</sub></p>

> [!WARNING]
> O dcode ainda não tem sandbox. Ele edita arquivos do diretório que você abriu sem perguntar, e um comando que você permite pode fazer tudo que o seu usuário pode. Leia cada comando antes de permitir, e use o dcode só num repositório em que você confia, com o seu trabalho já commitado.

## Por que eu fiz um harness do zero

O mesmo modelo resolve a tarefa numa ferramenta e se enrola em outra. Eu queria entender essa diferença por dentro, e o dcode é onde eu testo as minhas respostas.

A primeira versão chegou na 0.23 e fazia bastante coisa. Tanta coisa que eu já não conseguia provar quais ajudavam, o que é meio constrangedor quando foi você quem pôs todas lá. Em dezembro de 2026 eu joguei o código fora, fiquei com as specs e recomecei com três regras:

1. O que o código consegue garantir não fica por conta do prompt. Dá para pedir ao modelo, com toda a educação, que não edite um arquivo que ele não leu. Numa conversa longa ele esquece. Aqui a ferramenta recusa a edição e diz o que ele tem que fazer antes.
2. Recurso novo só entra se existir uma falha contada que peça por ele. Já abri uma exceção, para instruções, memória e fluxo de trabalho, e ela está escrita no [roadmap](docs/pm/ROADMAP.pt-BR.md) para eu não fingir que não abri.
3. Toda conversa diz quanto custou, e no fim eu digo se ela resolveu. É com isso que eu decido o que fazer depois.

A maior parte do código quem escreve são agentes, uma tarefa por vez, com teste e revisão. O meu trabalho é decidir as regras, cortar o escopo e dizer não. Dá para acompanhar tudo em [`docs/`](docs/): as specs, o backlog e as decisões, inclusive as que eu mudei no caminho.

Ainda não tenho o número que diz se isso resolve mais tarefas do que as ferramentas que já existem. Medir isso é a última fase do roadmap. Enquanto ela não chega, eu escrevo sobre o que vou aprendendo em [codeplain.dev](https://codeplain.dev).

## Conteúdo

- [O que ele faz](#o-que-ele-faz)
- [Instalar](#instalar)
- [Primeira conversa](#primeira-conversa)
- [Comandos e teclas](#comandos-e-teclas)
- [Como funciona um turno](#como-funciona-um-turno)
- [Segurança e privacidade](#segurança-e-privacidade)
- [Custo e uso](#custo-e-uso)
- [Configuração](#configuração)
- [Arquitetura](#arquitetura)
- [Desenvolvimento](#desenvolvimento)
- [O que falta](#o-que-falta)

## O que ele faz

- Lê, escreve e edita arquivos, e roda comandos. São as quatro ferramentas dele: `read`, `write`, `edit` e `bash`.
- Pergunta antes de cada comando. Se ninguém responder em dois minutos, a resposta é não.
- Recusa editar um arquivo que o modelo não leu do jeito que ele está agora. Se você mudou o arquivo no seu editor enquanto isso, o modelo tem que ler de novo.
- Grava a conversa em disco enquanto ela acontece, então dá para fechar o terminal e continuar depois.
- Conta tokens e custo de cada chamada ao modelo, e pergunta para você como a conversa terminou.
- Tem a interface em português do Brasil e em inglês.
- É um binário estático só, para macOS e Linux, sem mais nada para instalar.

Hoje ele funciona com os modelos Claude. O código que conhece a família do modelo fica separado do código que transporta os bytes, então dá para acrescentar outra família sem mexer no laço do agente.

## Instalar

> [!NOTE]
> Ainda não há release publicado, então o comando abaixo para e avisa isso. Até o primeiro sair, instale [do código-fonte](#do-codigo-fonte).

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

Escreva o que você quer e aperte <kbd>Enter</kbd>. Quando o modelo quiser rodar um comando, o dcode mostra o comando inteiro: <kbd>a</kbd> permite e <kbd>d</kbd> nega.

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
| <kbd>Ctrl</kbd>+<kbd>R</kbd> | Escolhe outra conversa |
| <kbd>Esc</kbd> | Traz a mensagem da fila de volta para a linha |
| <kbd>PgUp</kbd>, <kbd>PgDn</kbd>, <kbd>Home</kbd>, <kbd>End</kbd> | Andam pela conversa |
| <kbd>?</kbd> | Mostra as teclas |
| <kbd>Ctrl</kbd>+<kbd>D</kbd> | Sai. A conversa fica gravada |

| Na linha de mensagem | O que faz |
|---|---|
| `/note <texto>` | Grava uma nota para você. O modelo não lê |
| `/verdict` | Diz como a conversa terminou, ou muda o que foi dito |
| `/lang pt-BR`, `/lang en` | Troca o idioma da interface |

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
    politica -- "arquivo dentro do projeto" --> roda[Roda a ferramenta]
    politica -- "comando" --> pergunta{Você permite?}
    politica -- "arquivo fora, ou escrita no .git" --> nega[Recusa e diz por quê]
    pergunta -- sim --> roda
    pergunta -- "não, ou passam dois minutos" --> nega
    roda --> resultado[O resultado vai para o log]
    nega --> resultado
    resultado --> log
```

A recusa volta para o modelo como resultado, com o motivo, para ele poder tentar outra coisa. O turno também para quando você interrompe, quando o modelo fica repetindo a mesma chamada ou depois de 50 rodadas. Nesse último caso, mande continuar se quiser que ele siga.

O log só cresce, e o contexto de cada chamada é montado a partir dele. Por isso o começo da conversa tem sempre os mesmos bytes, o que deixa o provedor reaproveitar o cache e cobrar menos pelo que já leu.

## Segurança e privacidade

O que o dcode garante no código, diga o modelo o que disser:

- As ferramentas de arquivo só trabalham dentro do diretório que você abriu. Link simbólico que leva para fora é recusado.
- As ferramentas de arquivo nunca escrevem dentro do `.git`, porque um hook gravado ali rodaria depois sem ninguém ter permitido.
- Cada comando precisa da sua resposta. Não existe "permitir sempre".
- A `DCODE_API_KEY` é retirada do ambiente de cada comando. O resto do seu ambiente vai junto.
- A chave vem só do ambiente. O dcode nunca grava a chave em disco e recusa a chave no arquivo de configuração.
- Arquivo de configuração dentro de um projeto não é lido, então um repositório não consegue escolher para onde a sua chave vai.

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

O veredito é seu: resolveu, resolveu com correção ou abandonou. O dcode pergunta quando você sai de uma conversa que mudou arquivos. Junto com as suas notas, ele mostra onde o agente falha, e é isso que decide o que a gente constrói depois.

## Configuração

Tudo tem um padrão, menos a chave. O arquivo é o `config.toml`:

```toml
[model]
name = "claude-opus-5-6"
# anthropic_workspace = "..."

[ui]
lang = "pt-BR"
```

Variável de ambiente ganha do arquivo.

| Variável | No arquivo | O que define |
|---|---|---|
| `DCODE_API_KEY` | nunca | A chave do modelo |
| `DCODE_MODEL` | `model.name` | O modelo. O padrão é `claude-opus-5-6` |
| `DCODE_BASE_URL` | `model.base_url` | Outro endereço para a API |
| `DCODE_ANTHROPIC_WORKSPACE` | `model.anthropic_workspace` | O workspace, para chave que não pertence a nenhum |
| `DCODE_LANG` | `ui.lang` | `pt-BR` ou `en`. O padrão é o idioma do seu sistema |
| `DCODE_CONFIG_DIR` | | Onde fica o `config.toml` |
| `DCODE_STATE_DIR` | | Onde ficam as conversas |
| `DCODE_SOCKET` | | O socket unix do daemon |
| `NO_COLOR` | | Qualquer valor desliga as cores |
| `DCODE_ASCII` | | `1` desenha a tela sem caracteres especiais |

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
| `internal/tools` | `read`, `write`, `edit` e `bash` |
| `internal/provider` | O transporte e a família do modelo |
| `internal/usage` | Tokens, custo, vereditos e notas |
| `internal/tui` | A interface de terminal, feita com [Bubble Tea](https://github.com/charmbracelet/bubbletea) |

As regras por trás de cada parte estão em [`docs/specs/architecture/`](docs/specs/architecture/). Algumas specs descrevem partes que ainda não existem no código.

## Desenvolvimento

```sh
make build    # bin/dcode
make check    # formatação, vet, testes com detector de corrida, piso de cobertura, build
```

O `make check` falha quando a cobertura de testes fica abaixo de 90%, no total ou em qualquer pacote fora de `cmd/`. O CI roda esse mesmo comando, no macOS e no Linux.

Antes de mudar alguma coisa, leia o [`AGENTS.md`](AGENTS.md). Ele tem as regras deste repositório para pessoas e agentes, e a primeira é a que mais importa: o trabalho começa numa tarefa do [backlog](docs/pm/BACKLOG.pt-BR.md). Se o que você quer não está lá, [abra uma issue](https://github.com/aguinelo/dcode/issues) para a gente conversar antes de você escrever o código.

## O que falta

O dcode está no começo. Na ordem do [roadmap](docs/pm/ROADMAP.pt-BR.md):

1. Carregar o `AGENTS.md` sozinho. Hoje o prompt manda o modelo ler o `AGENTS.md` ou o `CLAUDE.md`, e quem decide é o modelo.
2. Memória que dura de uma conversa para a outra.
3. Um fluxo de trabalho com passos que o agente não consegue pular.
4. Um sandbox em volta dos comandos, no macOS e no Linux.

Também não há compactação, então uma conversa muito longa acaba quando enche a janela do modelo. Windows não é suportado, e Claude é a única família de modelo.

Para uma dúvida, um bug ou um caso que faltou, [abra uma issue](https://github.com/aguinelo/dcode/issues). A saída do `dcode --version` ajuda, e o fim do `daemon.log` também; procure conteúdo privado nele antes de colar.

## Licença

[MIT](LICENSE)
