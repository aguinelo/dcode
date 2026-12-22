# dcode

A from-scratch rewrite of dcode (v1 is at https://github.com/aguinelo/dcode): same specs, minimal code, grown by daily use and measured from day one.

**Status:** phase 5. dcode reads and changes files and runs commands with a real model. It edits files inside the current directory by itself and asks before each command. There is no sandbox yet, so an approved command can do anything you can: until there is one, use dcode only on this repository.

```sh
make build
export DCODE_API_KEY=...    # a Claude API key; it is never written to disk
./bin/dcode                 # new conversation; -c continues the latest, -r chooses one
./bin/dcode stats           # what the latest conversation here used, cost and how it went; --days 7 for a period
./bin/dcode --scripted      # the same screen with a fixed script, no key and no cost
```

On the screen, `/note <text>` writes something down for you, not for the model, and `/verdict` says how the conversation went. dcode also asks for the verdict when you leave a conversation that changed files. `/lang en` or `/lang pt-BR` changes the language of the interface while the screen is open; to keep it, set `lang` under `[ui]` in `config.toml`, or `DCODE_LANG`.

`DCODE_MODEL` chooses another Claude model. The default is `claude-opus-5-6`. A key that belongs to no workspace also needs `DCODE_ANTHROPIC_WORKSPACE`, or `anthropic_workspace` under `[model]` in `config.toml`.

- Plan: [`docs/pm/PLAN.pt-BR.md`](docs/pm/PLAN.pt-BR.md)
- Roadmap: [`docs/pm/ROADMAP.pt-BR.md`](docs/pm/ROADMAP.pt-BR.md)
- Backlog: [`docs/pm/BACKLOG.pt-BR.md`](docs/pm/BACKLOG.pt-BR.md)
- Agent instructions: [`AGENTS.md`](AGENTS.md)
- Specs: [`docs/specs/architecture/`](docs/specs/architecture/)
