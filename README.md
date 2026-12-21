# dcode

A from-scratch rewrite of dcode (v1 is at https://github.com/aguinelo/dcode): same specs, minimal code, grown by daily use and measured from day one.

**Status:** phase 1. The screen runs on a daemon that records sessions and streams their events. Answers come from a fixed script, because there is no agent yet.

```sh
make build
./bin/dcode --scripted      # new conversation; -c continues the latest, -r chooses one
```

- Plan: [`docs/pm/PLAN.pt-BR.md`](docs/pm/PLAN.pt-BR.md)
- Roadmap: [`docs/pm/ROADMAP.pt-BR.md`](docs/pm/ROADMAP.pt-BR.md)
- Backlog: [`docs/pm/BACKLOG.pt-BR.md`](docs/pm/BACKLOG.pt-BR.md)
- Agent instructions: [`AGENTS.md`](AGENTS.md)
- Specs: [`docs/specs/architecture/`](docs/specs/architecture/)
