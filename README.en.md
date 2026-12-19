# We Extend (`we`)

A lightweight local AI coding agent in Go, inspired by pi: a single static
binary, simple YAML/JSON configuration, familiar commands, extensions
(prompt/MCP/skill, Go, Lua, Python), cloud and local LLMs, CLI and TUI with
parity, and RU/EN documentation.

- Concept: [`IDEA.md`](IDEA.md) ([PDF](IDEA.pdf))
- Agent rules: [`AGENTS.md`](AGENTS.md)
- Coding standard: [`CODING-STANDARD.md`](CODING-STANDARD.md)
- Specification: [`doc/SPEC/README.md`](doc/SPEC/README.md) (core is the next step)
- State: [`doc/ai/STATE.md`](doc/ai/STATE.md)
- Русский: [`README.md`](README.md)
- License: [`LICENSE`](LICENSE) (MIT)

`we` is a public pilot of the `ai-rnd` framework (`D-06`): the secondary
mission is to feed generalized lessons and improvements back into
`~/work/ai-rnd` as separate changes/reports.

## Stage

Scaffold and IDEA version `0.0.1` (product version `we` from `VERSION.txt`,
not `ai-rnd`). Version `0.0.1` stays until the first working build suitable
for operation; after that `we` is developed using `we` itself (self-hosting).
The normative SPEC and Go code are the next steps; until then `make check`
validates the scaffold, links, version and the IDEA.pdf fingerprint.

## Commands

```bash
make brief       # state summary
make check       # scaffold checks (L0/L1)
make idea-pdf    # IDEA.md -> IDEA.pdf
make hooks       # commit format git hooks
```
