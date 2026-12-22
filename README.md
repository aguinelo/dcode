<h1 align="center">dcode</h1>

<p align="center"><strong>The terminal coding agent with rules enforced in code and every conversation measured.</strong></p>

<p align="center">
  <a href="https://github.com/aguinelo/dcode/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/aguinelo/dcode/actions/workflows/ci.yml/badge.svg"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/aguinelo/dcode"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/github/license/aguinelo/dcode"></a>
</p>

<p align="center">English | <a href="README.pt-BR.md">Português</a></p>

dcode takes a request in plain language, reads your project, edits the files and runs the commands until the task is done. Around the model there is a *harness* in Go that decides what it may do, records every step and adds up the cost. When the conversation ends, you know what was done, what you spent and whether it solved the problem.

<p align="center"><img src="docs/assets/screen-approval.svg" width="820" alt="dcode in a terminal. It has read and edited total.py, and now asks whether it may run a Python command."></p>

<p align="center"><sub>The real screen, recorded against a test server that plays the model.</sub></p>

## What it does

- Reads, writes and edits files and runs commands, right in your terminal.
- Shows each action on the screen as it works, with the output one <kbd>Tab</kbd> away.
- Keeps the conversation on disk as it happens. Close the terminal and pick it up later, where you stopped.
- Takes new messages while it works and queues them.
- Speaks English and Brazilian Portuguese in the interface.
- Runs on macOS and Linux from one static binary, with nothing else to install.

It works with Claude models today. The code that knows about a model family is separate from the rest, so another one can be added without touching the agent loop.

## What makes it different

### Rules the model cannot forget

A rule that lives only in the prompt depends on the model remembering it, and in a long conversation it forgets. In dcode, whatever code can guarantee stays in code:

| When the model tries to | dcode |
|---|---|
| Edit a file it has not read | Refuses, and tells it to read first |
| Edit a file that changed since it was read | Demands a new read, so your work is not overwritten |
| Run a command | Shows the whole command and waits for your answer |
| Touch files outside the project | Refuses |
| Repeat the same call and get nowhere | Ends the turn |

Each refusal goes back to the model with the reason, so it can correct course by itself.

### One record, from start to finish

Everything that happens goes into a log that only grows, one file per conversation. What the model reads is built from that log, and the same log always gives the same context. You can audit what happened, and the repeated start of the conversation uses the provider's cache, which charges less for what it has already read.

### Open, with no telemetry

The code is MIT, and the specs that define each part are in the repository. The screen talks to the agent over HTTP, on a local socket, and other clients can use the same door. dcode collects no usage data.

## What it measures

| Measure | What it shows |
|---|---|
| Tokens | Input, output, read from the cache and written to the cache |
| Cost | An estimate in US dollars, with the date of the price table |
| Work | Turns, calls to the model and time |
| Verdict | Whether the conversation solved it, solved it after a fix, or was abandoned |
| Notes | What you wrote down along the way with `/note` |

`dcode stats` shows one conversation. `dcode stats --days 7` adds up the week and puts the cost and the verdict of each one side by side, so you can see what you paid and what you got for it. [See an example](#cost-and-usage).

## Contents

- [Install](#install)
- [First conversation](#first-conversation)
- [Commands and keys](#commands-and-keys)
- [How a turn works](#how-a-turn-works)
- [Safety and privacy](#safety-and-privacy)
- [Cost and usage](#cost-and-usage)
- [Configuration](#configuration)
- [Architecture](#architecture)
- [Development](#development)
- [Roadmap](#roadmap)

## Install

> [!WARNING]
> dcode has no sandbox yet. It edits files inside the directory you open without asking, and a command you allow can do anything your user can. Read each command before you allow it, and use dcode only in a repository you trust, with your work committed.

> [!NOTE]
> There is no published release yet, so the command below will stop and say so. Until the first one, install [from source](#from-source).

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

Write what you want and press <kbd>Enter</kbd>. When the model wants to run a command, dcode shows it whole: <kbd>a</kbd> allows and <kbd>d</kbd> denies.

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
| <kbd>Ctrl</kbd>+<kbd>R</kbd> | Chooses another conversation |
| <kbd>Esc</kbd> | Brings the queued message back to the line |
| <kbd>PgUp</kbd>, <kbd>PgDn</kbd>, <kbd>Home</kbd>, <kbd>End</kbd> | Move through the conversation |
| <kbd>?</kbd> | Shows the keys |
| <kbd>Ctrl</kbd>+<kbd>D</kbd> | Quits. The conversation stays recorded |

| On the message line | What it does |
|---|---|
| `/note <text>` | Writes something down for you. The model does not read it |
| `/verdict` | Says how the conversation went, or changes what you said |
| `/lang en`, `/lang pt-BR` | Changes the language of the interface |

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
    policy -- "file inside the project" --> run[Run the tool]
    policy -- "command" --> ask{You allow it?}
    policy -- "file outside, or a write in .git" --> no[Refuse and say why]
    ask -- yes --> run
    ask -- "no, or two minutes pass" --> no
    run --> result[Result goes to the log]
    no --> result
    result --> log
```

A refusal goes back to the model as a result, with the reason, so it can try something else. A turn also stops when you interrupt it, when the model keeps repeating the same call, or after 50 rounds. In the last case, tell it to continue if you want more.

The log only grows, and the context of each call is built from it. The start of the conversation is therefore always the same bytes, which lets the provider reuse its cache and charge less for what it has already read.

## Safety and privacy

What dcode does by itself, in code, whatever the model says:

- File tools work only inside the directory you opened. Symbolic links that lead outside are refused.
- File tools never write inside `.git`, because a hook written there would run later without anyone allowing it.
- Each command needs your answer. There is no "always allow".
- `DCODE_API_KEY` is taken out of the environment of each command. The rest of your environment goes in.
- The key comes only from the environment. dcode never writes it to disk and refuses to read it from the configuration file.
- A configuration file inside a project is not read, so a repository cannot choose where your key is sent.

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
```

An environment variable wins over the file.

| Variable | In the file | What it sets |
|---|---|---|
| `DCODE_API_KEY` | never | The key of the model |
| `DCODE_MODEL` | `model.name` | The model. `claude-opus-5-6` by default |
| `DCODE_BASE_URL` | `model.base_url` | Another address for the API |
| `DCODE_ANTHROPIC_WORKSPACE` | `model.anthropic_workspace` | The workspace, for a key that belongs to none |
| `DCODE_LANG` | `ui.lang` | `en` or `pt-BR`. By default, the language of your system |
| `DCODE_CONFIG_DIR` | | Where `config.toml` is |
| `DCODE_STATE_DIR` | | Where the conversations are |
| `DCODE_SOCKET` | | The unix socket of the daemon |
| `NO_COLOR` | | Any value turns colors off |
| `DCODE_ASCII` | | `1` draws the screen without special characters |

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
| `internal/tools` | `read`, `write`, `edit` and `bash` |
| `internal/provider` | The transport and the model family |
| `internal/usage` | Tokens, cost, verdicts and notes |
| `internal/tui` | The terminal interface, on [Bubble Tea](https://github.com/charmbracelet/bubbletea) |

The rules behind each part are in [`docs/specs/architecture/`](docs/specs/architecture/), in Portuguese. Some specs describe parts that do not exist in the code yet.

## Development

```sh
make build    # bin/dcode
make check    # formatting, vet, tests with the race detector, coverage floor, build
```

`make check` fails when test coverage falls below 90%, in total or in any package outside `cmd/`. The same command runs in CI, on macOS and Linux.

Before you change something, read [`AGENTS.md`](AGENTS.md). It holds the rules of this repository for people and agents, and the first one matters most: work starts from a task in the [backlog](docs/pm/BACKLOG.pt-BR.md). If what you want is not there, [open an issue](https://github.com/aguinelo/dcode/issues) so we can talk about it before you write the code.

## Roadmap

dcode is early software. What comes next, in the order of the [full plan](docs/pm/ROADMAP.pt-BR.md):

1. Loading `AGENTS.md` by itself. Today the prompt tells the model to read `AGENTS.md` or `CLAUDE.md`, and the model decides.
2. Memory that lasts from one conversation to the next.
3. A workflow with steps the agent cannot skip.
4. A sandbox around commands, on macOS and Linux.

There is also no compaction, so a very long conversation ends when it fills the model's window. Windows is not supported, and Claude is the only model family.

For a question, a bug or a missing case, [open an issue](https://github.com/aguinelo/dcode/issues). The output of `dcode --version` helps, and so does the end of `daemon.log`; look for private content before you paste it.

## License

[MIT](LICENSE)

Created by [Aguinelo Koczkodai](https://github.com/aguinelo), of [codeplain.dev](https://codeplain.dev).
