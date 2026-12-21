# dcode-core

A from-scratch rewrite of dcode: an agentic coding harness in Go (a daemon, a
terminal client, and the agent loop between them). Same specs as v1, minimal
code, grown by real daily use and measured from day one.

These are the instructions for **any** agent working in this repository.

## Read first

1. `docs/pm/PLAN.pt-BR.md` — what v0 is, what is out, and the growth rule.
2. `docs/pm/BACKLOG.pt-BR.md` — the task list. Work only on tasks listed there.
3. The spec family named by your task, under `docs/specs/architecture/<family>/`.
4. `docs/conventions/` — language, testing, Go review, versioning.

## Specs

- The specs were copied from dcode v1 and are the source of truth.
- Precedence: `.r.spec.md` > `.p.spec.md` / `.config.spec.md` > `.i.spec.md`.
- The v1 `.i` files describe the full build. For v0, follow the **cut** written
  in the backlog task. If the cut and a `.r` or `.p` disagree, stop and ask.
- Use exactly the names and types the `.p` defines.
- Never edit a spec to make code pass. Propose the change in the PR description.

## Rules

- Do what the task asks; nothing more. No feature outside the backlog.
- One task, one branch (`task/T<nn>-<slug>`), one PR. No "and" in the title.
- Every task ships with tests. Deterministic behaviour is asserted in `go test`.
- All code, identifiers, comments and commit messages in English.
- Text the model reads (tool descriptions, tool errors, prompt) stays in English.
- Every failure fails explicitly, with a visible message. Never silent.
- Keep files under 500 lines. No cgo. Standard library first.
- Never commit secrets or `.env` files. No `Co-Authored-By` trailer.
- Do not port v1 code wholesale. Rewrite from the spec; v1 is a reference for
  how a rule was solved, not a source to copy from. The exception is a package
  the backlog task explicitly says to port.

## Task flow

1. Pick the first task in the backlog with status `todo` whose dependencies are `done`.
2. Set it to `doing` in the backlog, on your branch.
3. Implement the cut, with tests. Run `make check` before opening the PR.
4. In the PR description: what was built, what was left out on purpose, and how
   each acceptance criterion was verified (command and output).
5. Set the task to `review`. The PM reviews against the spec and the criteria.

## Scope guard

v0 runs **only on this repository** until the sandbox task is done. Do not
point it at other projects before that.
