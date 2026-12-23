<h1 align="center">dcode</h1>

<p align="center"><strong>Open source AI coding agent for the terminal, with the cost of every task measured.</strong></p>

<p align="center">
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/aguinelo/dcode"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/github/license/aguinelo/dcode"></a>
</p>

<p align="center">English | <a href="README.pt-BR.md">Português</a></p>

dcode is an open source (MIT) AI coding agent, written in Go, that runs in your terminal. It reads your codebase, edits files, runs commands, tests and Git, and works through multi-step tasks from a request in plain language. Commands run in a sandbox: work inside the project goes on without interrupting you, and leaving it needs your yes. Every conversation records what it used in tokens and in dollars.

<p align="center"><a href="#install"><b>Install</b></a> &nbsp;|&nbsp; <a href="#highlights"><b>Highlights</b></a> &nbsp;|&nbsp; <a href="#how-a-turn-works"><b>How it works</b></a> &nbsp;|&nbsp; <a href="#roadmap"><b>Roadmap</b></a></p>

<p align="center"><img src="docs/assets/screen-approval.svg" width="820" alt="dcode in a terminal. It has read and edited total.py, and now asks whether it may run a Python command."></p>

<p align="center"><sub>The real screen, recorded against a test server that plays the model.</sub></p>

## Highlights

- **Cost per task:** tokens and estimated cost in dollars for each conversation, next to the result you marked: solved, solved after a fix, or abandoned. `dcode stats --days 7` [adds up the week](#cost-and-usage).
- **You decide what leaves the project:** work inside it runs in a sandbox without interrupting you. The network, files outside and secrets wait for your yes, and no answer in two minutes counts as a no. [Three modes](#modes) say how far it goes: only read, work in the project, or no limit.
- **Done means checked:** an agent that changed files does not finish before running the [command that checks your project](#the-required-check). The program holds this step. If the check fails, the agent goes back to work or says that it failed.
- **Protected edits:** the agent only edits a file it has already read. If you changed the file meanwhile, the edit is refused until it reads your version.
- **Fast and light:** opens in 29 ms and uses 13 MB of memory, [less than Claude Code, Codex and OpenCode](#comparison). It is a single executable, a 4 MB download, with no Node, Python or Docker.
- **Lean prompt:** dcode's own system prompt is under 350 words, and the history is built to use the provider's cache, which charges less for what the model has already read.
- **Sessions that continue:** close the terminal and resume the conversation later, where it stopped.
- **Private:** dcode talks straight to the model's API, with your key. There is no server in between and no telemetry, and conversations stay on your machine.
- **Open to other clients:** the agent runs as a local service with an HTTP API, and the terminal screen is one possible client.
- **Price:** free. You pay only for your use of the model's API.

It runs on macOS and Linux, with Claude models, and its interface speaks English and Brazilian Portuguese.

## Comparison

| | dcode | Claude Code | Codex | OpenCode |
|---|---:|---:|---:|---:|
| Idle memory | **13 MB** | 41 MB | 94 MB | 299 MB |
| Time to open | **29 ms** | 68 ms | 45 ms | 243 ms |
| Size of the executable | **10 MB** | 324 MB | 285 MB | 224 MB |

Measured on 2026-12-22 on an Apple M5, with Claude Code 2.1.355, Codex 0.179.0 and OpenCode 2.6.7, in an empty conversation with no call to a model. The numbers are about weight, not about the quality of the code, and the other three have more features. [Method, script and data](docs/benchmarks/2026-12-22-terminal-agents.md).

## What you can ask

```text
the total of the cart is wrong, find out why and fix it
add an endpoint that exports the orders as CSV, with tests
this test fails now and then in CI, find the cause
explain how login works in this project
```

## Contents

- [Install](#install)
- [First conversation](#first-conversation)
- [Commands and keys](#commands-and-keys)
- [Modes](#modes)
- [How a turn works](#how-a-turn-works)
- [Safety and privacy](#safety-and-privacy)
- [Cost and usage](#cost-and-usage)
- [Configuration](#configuration)
- [Architecture](#architecture)
- [Development](#development)
- [Roadmap](#roadmap)

## Install

> [!WARNING]
> dcode edits files and runs commands inside the directory you open without asking, so have your work committed.

macOS needs nothing else. On Linux the sandbox is [bubblewrap](https://github.com/containers/bubblewrap), from the package of the same name: `apt install bubblewrap`, `dnf install bubblewrap` or `pacman -S bubblewrap`. Without it, dcode says what is missing and does not open.

```sh
curl -fsSL https://raw.githubusercontent.com/aguinelo/dcode/main/install.sh | sh
```

This puts `dcode` in `~/.local/bin`, without `sudo`. It works on macOS and Linux, on Intel/AMD (`amd64`) and ARM (`arm64`).

The script compares the SHA-256 of the download with the checksums of the release and stops if they differ. It also tries to find out whether the whole release was replaced, using digests written in the script itself or, if you have `cosign` 3, the signature of the release. When neither is possible it says so in its last line.

To choose the version or the directory:

```sh
curl -fsSL https://raw.githubusercontent.com/aguinelo/dcode/main/install.sh | DCODE_VERSION=v1.2.3 DCODE_INSTALL_DIR=~/bin sh
```

<details open>
<summary>Other ways to install</summary>

**By hand.** Download the archive of your system and `checksums.txt` from the [releases page](https://github.com/aguinelo/dcode/releases), check one against the other, and put the `dcode` binary somewhere in your `PATH`.

<a id="from-source"></a>**From source**, with the Go version in [`go.mod`](go.mod):

```sh
git clone https://github.com/aguinelo/dcode
cd dcode
make build
./bin/dcode --version
```

</details>

To update, run the install command again. dcode never updates itself. To uninstall, delete the binary; your conversations stay in the [state directory](#where-things-are) until you delete them too.

## First conversation

You need a Claude API key, created at [platform.claude.com](https://platform.claude.com). API usage is billed to that account.

```sh
export DCODE_API_KEY=...
cd your-project
dcode
```

Write what you want and press <kbd>Enter</kbd>. When something needs your permission, dcode shows the whole command, or the file, and says what you would be allowing: <kbd>a</kbd> allows and <kbd>d</kbd> denies.

To look around without a key or any cost, run `dcode --scripted`. It opens the same screen, answered by a fixed script.

If your key belongs to no workspace, the API also asks for a workspace id. Set it in `DCODE_ANTHROPIC_WORKSPACE`.

## Commands and keys

| Command | What it does |
|---|---|
| `dcode` | Starts a conversation in the current directory |
| `dcode -c`, `--continue` | Goes on with the latest conversation of this directory |
| `dcode -r`, `--resume` | Lets you choose a conversation |
| `dcode --scripted` | Answers from a fixed script instead of a model |
| `dcode stats` | Says what the latest conversation used and cost |
| `dcode stats <id>` | The same, for one conversation |
| `dcode stats --days 7` | Adds up the conversations of the last days |
| `dcode serve` | Runs only the daemon, for other clients |
| `dcode --version` | Says which build this is |

| Key | On the screen |
|---|---|
| <kbd>Enter</kbd> | Sends the message. During a turn it waits in a queue |
| <kbd>Shift</kbd>+<kbd>Enter</kbd>, <kbd>Alt</kbd>+<kbd>Enter</kbd> or <kbd>Ctrl</kbd>+<kbd>J</kbd> | Breaks the line |
| <kbd>Ctrl</kbd>+<kbd>C</kbd> | Interrupts the turn. With no turn it clears the line, and pressed again it quits |
| <kbd>Tab</kbd> | Opens and closes the output of the tools |
| <kbd>Shift</kbd>+<kbd>Tab</kbd> | Goes to the next [mode](#modes) |
| <kbd>Ctrl</kbd>+<kbd>R</kbd> | Chooses another conversation |
| <kbd>Esc</kbd> | Brings the queued message back to the line |
| <kbd>PgUp</kbd>, <kbd>PgDn</kbd>, <kbd>Home</kbd>, <kbd>End</kbd> | Move through the conversation |
| <kbd>?</kbd> | Shows the keys |
| <kbd>Ctrl</kbd>+<kbd>D</kbd> | Quits. The conversation stays recorded |

| On the message line | What it does |
|---|---|
| `/note <text>` | Writes something down for you. The model does not read it |
| `/verdict` | Says how the conversation went, or changes what you said |
| `/mode`, `/mode plan` | Shows or changes the [mode](#modes) |
| `/lang en`, `/lang pt-BR` | Changes the language of the interface |

Type `/` to see the commands: <kbd>Tab</kbd> completes and <kbd>Enter</kbd> uses. Their names are in English in every language of the interface. A command that does not exist stays on the line, with a warning, and does not go to the model.

## Modes

The mode says what dcode can do in this conversation. It is always on screen, next to the model and the folder of the project.

| Mode | Files | Commands | Asks you |
|---|---|---|---|
| `plan` | Only reads | In a sandbox that writes nowhere, with no network | Never: what is not reading is refused |
| `assist` | Changes the project | In a sandbox that writes only in the project | To use the network, leave the project or touch secrets and git |
| `auto` | Changes any file | With no sandbox and with the network | Only about what destroys or publishes, and about secrets and git in the project |

A conversation starts in `assist`. Change it with <kbd>Shift</kbd>+<kbd>Tab</kbd> or with `/mode`, even in the middle of a turn: what is running goes on as it started, and the next action already follows the new mode. In `auto` a command can do anything your user can, so use it where a mistake costs little, such as a disposable machine.

## How a turn works

A turn starts with your message and ends when the model answers without asking for a tool. In between there can be many calls to the model.

```mermaid
flowchart TD
    you([You ask for a change]) --> log[(Session log)]
    log --> build[Build the context from the log]
    build --> model[Call the model]
    model --> wants{Does it want a tool?}
    wants -- no --> done([Answer on the screen])
    wants -- yes --> policy{What does the policy say?}
    policy -- "work inside the project" --> run[Run the tool, commands in the sandbox]
    policy -- "network, files outside, .git, .env, or a command that destroys" --> ask{You allow it?}
    ask -- yes --> run
    ask -- "no, or two minutes pass" --> no[Refuse and say why]
    run --> result[Result goes to the log]
    no --> result
    result --> log
```

A refusal goes back to the model as a result, with the reason, so it can try something else. A turn also stops when you interrupt it, when the model keeps repeating the same call, or after 50 rounds. In the last case, tell it to continue if you want more.

The log only grows, and the context of each call is built from it. The start of the conversation is therefore always the same bytes, which lets the provider reuse its cache and charge less for what it has already read.

## Safety and privacy

What dcode does by itself, in code, whatever the model says:

- The system itself holds each command, through Seatbelt on macOS and bubblewrap on Linux. In `assist`, the default [mode](#modes), it writes only in the project, in temporary directories and in the caches of toolchains such as Go and npm. It has no network, except servers on your own machine, on macOS, or those the command starts itself, on Linux.
- In the sandbox, a command cannot write the hooks and settings of git, which would run later outside it. It also cannot read where credentials usually are, such as `~/.aws` and `~/.ssh`, nor the environment of other programs.
- dcode asks before a command uses the network or leaves the sandbox, before it reads or changes a file outside the project, and before it touches `.env`, keys, lock files, `.git` and `.dcode`. It also asks about commands that destroy or publish, such as `rm -rf`, `git push --force` and `npm publish`.
- A yes is for one call. There is no "always allow".
- If the sandbox cannot be used on your machine, dcode says why and does not open the conversation.
- `DCODE_API_KEY` is taken out of the environment of each command. The rest of your environment goes in.
- The key comes only from the environment. dcode never writes it to disk and refuses to read it from the configuration file.
- A configuration file inside a project is not read, so a repository cannot choose where your key is sent.

The sandbox has limits. A command can read most of your files, the project's `.env` included, and what it prints goes to the model. On macOS it reaches servers on your own machine, such as a local database. Asking about destructive commands is attention, not a barrier: the same thing can be written in another way.

On Linux there are three more things to know:

- Each command gets an empty `/tmp`, which goes away when it ends. `/var/tmp` stays.
- A new git repository made by a command, in a place where there was none, is only put aside after the command ends: its `.git` becomes `.git.held`, and the model is told.
- Ubuntu 24.04 and later stop bubblewrap by default. dcode shows the commands that allow it.

What leaves your machine is what the model needs: your messages, the content of the files it reads and the output of the commands it runs, all sent to the API you configured. dcode has no telemetry and does not look for new versions.

The conversations, with that same content, stay on your disk without encryption. If a file or a command shows a secret, the secret is in the log too.

Found a security problem? Please do not write the details in public. [Open an issue](https://github.com/aguinelo/dcode/issues) that only asks for a private way to send them.

## Cost and usage

```text
$ dcode stats
the total of the cart is wrong, find out why
01MAF4V4AHEW093CMGWCRHKDC8

Model       claude-opus-5-6
Turns       1 in 3 s
Calls       3
Tokens      27 input, 60 output, 0 read from the cache, 0 written to the cache
Cost        US$ 0.0013
Verdict     solved

Prices of 2026-12-22.
```

These numbers come from the test server of the picture above; a real task uses far more tokens. The cost is an estimate from a price table inside dcode, dated in the last line. The bill of your provider is what counts.

The verdict is yours: solved, solved after you corrected it, or abandoned. dcode asks when you leave a conversation that changed files. Together with your notes, it shows where the agent does well and where it fails in your project.

## Configuration

Everything has a default except the key. The file is `config.toml`:

```toml
[model]
name = "claude-opus-5-6"
# anthropic_workspace = "..."

[ui]
lang = "en"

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

An environment variable wins over the file.

| Variable | In the file | What it sets |
|---|---|---|
| `DCODE_API_KEY` | never | The key of the model |
| `DCODE_MODEL` | `model.name` | The model. `claude-opus-5-6` by default |
| `DCODE_BASE_URL` | `model.base_url` | Another address for the API |
| `DCODE_ANTHROPIC_WORKSPACE` | `model.anthropic_workspace` | The workspace, for a key that belongs to none |
| `DCODE_LANG` | `ui.lang` | `en` or `pt-BR`. By default, the language of your system |
| `DCODE_BEHAVIOR_INSTRUCTIONS_ENABLED` | `behavior.instructions_enabled` | `false` stops reading the [instruction files](#instruction-files) |
| `DCODE_SANDBOX_MODE` | `sandbox.mode` | What new conversations can do: `read-only`, `workspace-write` (the default) or `full-access` |
| `DCODE_APPROVAL_POLICY` | `sandbox.approval_policy` | When dcode asks: `untrusted` before each change and command, `on-request` (the default) to go beyond the limit, or `never`, which refuses instead of asking |
| `DCODE_SANDBOX_BACKEND` | `sandbox.backend` | `auto` (the default), `seatbelt`, `bubblewrap` or `none`, which only goes with `full-access` |
| `DCODE_VERIFY_COMMAND` | `verify.command` | The command that [checks the project](#the-required-check) |
| `DCODE_DONE_ENABLED` | `done.enabled` | `false` lets a task end without the check |
| `DCODE_MEMORY_ENABLED` | `memory.enabled` | `false` turns [memory](#memory) off: nothing is read or noted |
| `DCODE_MEMORY_MAX_ENTRIES` | `memory.max_entries` | How many notes a conversation starts with. 40 by default |
| `DCODE_CONFIG_DIR` | | Where `config.toml` is |
| `DCODE_STATE_DIR` | | Where the conversations are |
| `DCODE_SOCKET` | | The unix socket of the daemon |
| `NO_COLOR` | | Any value turns colors off |
| `DCODE_ASCII` | | `1` draws the screen without special characters |

### Instruction files

dcode reads `CLAUDE.md`, `AGENTS.md` and `DCODE.md` when a conversation starts, and gives them to the model with the name of each one. It looks first in the configuration directory, for what you want in every project, and then in the directory where you opened dcode. Where two files disagree, the later one wins: the project over yours, and `DCODE.md` over `AGENTS.md` over `CLAUDE.md`.

- A conversation keeps the instructions it started with. A change in a file is for the next one.
- No instruction changes the sandbox or removes a question. Both are code and do not read these files.
- A file that is there and cannot be read stops the turn and says why. The limit is 64 KiB each, and a link in a project cannot lead out of it.
- Files in subdirectories are not loaded, and an `@file` inside `CLAUDE.md` is not expanded.

### Memory

When the model finds out something that is written nowhere and would cost time to find out again, it can note it with the `remember` tool. The next conversation starts knowing it.

The notes are in `.dcode/memory.md`, inside the project. It is Markdown: review it in the diff, change it or delete from it, and commit it if you want the team to have it.

```markdown
## gotcha: make test needs go generate first
<!-- aprendido em 2026-12-22 · commit a2c6e69 -->

`make test` fails with `undefined: Summary.Rows` when the generated files are old.
```

- There are three types: `gotcha`, `decision` and `convention`.
- Anything a person wrote in an instruction file comes after the notes, and wins over them.
- dcode only adds to the end of the file. It never rewrites or deletes a note.
- A note made at a commit that the repository no longer has is shown to the model as doubtful.
- Past the limit the newest notes stay, and the model is told how many were left out.

### The required check

When dcode changes files, it does not end the task before running the command that checks your project. The program holds this step, so the model cannot skip it.

- If the check fails, the model gets the output and goes back to work.
- If it still fails after two more tries, the task ends saying so and showing the output.
- If it passes, the summary of the task says `checked`.
- With no command set, dcode says that nothing was checked.
- A conversation that only read files runs nothing.

The check runs in the sandbox, without asking. The configuration file is the same for every project, so when each one has its own command, set it where you start dcode:

```bash
DCODE_VERIFY_COMMAND="npm test" dcode
```

Changes made by a command, and not by the file tools, are only noticed inside a git repository.

### Where things are

| | macOS | Linux |
|---|---|---|
| Configuration | `~/Library/Application Support/dcode` | `~/.config/dcode` |
| Conversations and `daemon.log` | `~/.local/state/dcode` | `~/.local/state/dcode` |

`XDG_CONFIG_HOME` and `XDG_STATE_HOME` are respected on both.

## Architecture

The screen and the agent are two parts that talk over HTTP on a unix socket. Running `dcode` starts both in one process. If a daemon is already running, the screen uses that one. To keep several windows open, run `dcode serve` first: without it, the window that opened first holds the daemon, and closing it disconnects the others.

```mermaid
flowchart LR
    tui["Screen<br/>internal/tui"] -- "HTTP: messages, answers" --> server["Daemon<br/>internal/server"]
    server -- "SSE: events" --> tui
    server --> session["Session and log<br/>internal/session"]
    session --> loop["Agent loop<br/>internal/loop"]
    loop --> context["Context<br/>internal/contextengine"]
    loop --> policy["Policy<br/>internal/policy"]
    loop --> tools["Tools<br/>internal/tools"]
    loop --> provider["Provider<br/>internal/provider"]
    provider --> api[("Model API")]
    session --> disk[("One JSONL file<br/>per conversation")]
```

| Package | What it holds |
|---|---|
| `internal/protocol` | The events and types the daemon and its clients share |
| `internal/session` | Conversations and their append-only logs |
| `internal/loop` | The turn: ask the model, run what it asks for, repeat |
| `internal/contextengine` | Turns a log into what the model reads, always with the same result |
| `internal/behavior` | The system prompt |
| `internal/policy` | Decides whether a tool call runs, asks or is refused |
| `internal/sandbox` | Runs each command so that the system holds it |
| `internal/tools` | `read`, `write`, `edit`, `bash` and `remember` |
| `internal/vcs` | What dcode asks git, always without changing anything |
| `internal/memory` | The notes that pass from one conversation to the next |
| `internal/provider` | The transport and the model family |
| `internal/usage` | Tokens, cost, verdicts and notes |
| `internal/tui` | The terminal interface, on [Bubble Tea](https://github.com/charmbracelet/bubbletea) |

The rules behind each part are in [`docs/specs/architecture/`](docs/specs/architecture/), in Portuguese. Some specs describe parts that do not exist in the code yet.

## Development

```sh
make build    # bin/dcode
make check    # formatting, vet, tests with the race detector, coverage floor, build
```

`make check` fails when test coverage falls below 90%, in total or in any package outside `cmd/`. `make hooks`, once in each clone, makes a push run it first on macOS and, with Docker, on Linux. GitHub runs no tests: it checks the evidence that the push sent in `refs/gate/<commit>`.

Before you change something, read [`AGENTS.md`](AGENTS.md). It holds the rules of this repository for people and agents, and the first one matters most: work starts from a task in the [backlog](docs/pm/BACKLOG.pt-BR.md). If what you want is not there, [open an issue](https://github.com/aguinelo/dcode/issues) so we can talk about it before you write the code.

## Roadmap

dcode is early software. What comes next, from the [full plan](docs/pm/ROADMAP.pt-BR.md), comes out of its use in real projects: each improvement answers a failure that was seen and measured.

There is also no compaction, so a very long conversation ends when it fills the model's window. Windows is not supported, and Claude is the only model family.

For a question, a bug or a missing case, [open an issue](https://github.com/aguinelo/dcode/issues). The output of `dcode --version` helps, and so does the end of `daemon.log`; look for private content before you paste it.

## License

[MIT](LICENSE)

Created by [Aguinelo Koczkodai](https://github.com/aguinelo), of [codeplain.dev](https://codeplain.dev).
