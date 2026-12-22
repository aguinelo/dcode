# Startup, memory and size of terminal coding agents

Measured on 2026-12-22, on an Apple M5 with 16 GB and macOS 27.0.1.

| | Version | Time to first input | Idle memory | Executable |
|---|---|---:|---:|---:|
| dcode | main, 2026-12-22 | 29.4 ms (25.6 to 30.0) | 12.6 MB (12.2 to 13.2) | 9.7 MB |
| Claude Code | 2.1.355 | 68.0 ms (63.6 to 75.3) | 41.2 MB (40.7 to 41.4) | 323.9 MB |
| Codex | 0.179.0 | 44.9 ms (40.9 to 61.5) | 94.1 MB (84.4 to 98.6) | 285.1 MB |
| OpenCode | 2.6.7 | 243.4 ms (235.5 to 330.3) | 298.6 MB (296.6 to 304.5) | 223.8 MB |

Medians, with the lowest and the highest value.

## Method

- **Time to first input** goes from the start of the process until text typed on the keyboard shows on the screen. 15 launches of each agent, in turns.
- **Idle memory** is the physical footprint macOS reports, added up for the process and its children, 5 seconds after the first input. 5 launches of each agent, with the four open together.
- **Executable** is the size of the main file, unpacked. dcode was built with the flags of a release.
- Each agent ran in an empty home and an empty Git repository, with no plugins, a fake key and a model address that does not exist. One launch before the measurements, not counted, let it set itself up.

## What this does not say

No model was called and no task was done, so these numbers say nothing about the quality of the work, the speed of a task or the memory of a long conversation. dcode also does less than the other three, and that is part of why it is lighter.

The [script](2026-12-22-terminal-agents.py) and the [raw values](2026-12-22-terminal-agents.json) are in this directory.
