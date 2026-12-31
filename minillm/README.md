# we-minillm

Compact local LLM on the CPU behind an OpenAI-compatible loopback HTTP API.
It serves a Qwen3 Q4_K_M GGUF model from a small catalog — Qwen3-0.6B by
default, Qwen3-1.7B and Qwen3-4B opt-in (weights under the Apache-2.0
license) — and downloads the weights on demand. It is a separate Go
module and executable (`github.com/azorg/we-minillm`): it does not import the
`we` core, and the `we` executable does not contain it. Inference runs
in-process in pure Go (`github.com/ThiraSoft/golem`), with `CGO_ENABLED=0`
and no Python or system LLM runtime.

`we` uses it without configuration as a local fallback: when `models.yaml`
has no models, `we` probes Ollama and an OpenAI-compatible server, reuses an
already running `we-minillm` (probed at `WE_MINILLM_URL`), and only if none is
running starts `we-minillm serve` when the binary and the weights are present
(see "Integration with `we`" below).

## Build

```sh
make build-minillm           # bin/we-minillm (from repository root)
```

or directly:

```sh
cd minillm
CGO_ENABLED=0 go build -trimpath -o ../bin/we-minillm ./cmd/we-minillm
```

Linux-only today: the GGUF backend uses `syscall.Munmap` and
`purego.Dlopen`, so `we-minillm` does not cross-compile for Windows and is
not part of `make build-windows`.

## Model download

```sh
we-minillm models                        # catalog: id, bytes, context, file, default
we-minillm download                      # Qwen3-0.6B Q4_K_M (~378 MiB), verified by size and SHA-256
we-minillm download -model qwen3-1.7b    # larger opt-in model (~1.0 GiB); also qwen3-4b (~2.3 GiB)
we-minillm download -force               # download again even when a valid model exists
```

Options: `-model ID` (default `qwen3-0.6b`), `-models-dir DIR` (default
`~/.we/models`), `-force`. Environment: `WE_MINILLM_MODELS_DIR`.

| ID | File | Size | License |
|---|---|---:|---|
| `qwen3-0.6b` (default) | `Qwen3-0.6B-Q4_K_M.gguf` | 396 705 472 B | Apache-2.0 |
| `qwen3-1.7b` | `Qwen3-1.7B-Q4_K_M.gguf` | 1 107 409 472 B | Apache-2.0 |
| `qwen3-4b` | `Qwen3-4B-Q4_K_M.gguf` | 2 497 281 312 B | Apache-2.0 |

Weights come from the `unsloth/Qwen3-*-GGUF` mirrors on Hugging Face and are
never stored in the repository or inside the binary.

`download` always prints the source URL, size, SHA-256 and target path on
stderr (`we-minillm: model ...`, `we-minillm: source ...`, `we-minillm:
target ...`). If the built-in download fails, it prints manual instructions
(`we-minillm: manual download: ...`) with the same URL and target so the file
can be fetched with `curl`/`wget` (optionally via a proxy), placed at the
target path and checked with `sha256sum`; a later `we-minillm download` then
reuses the verified file.

## Serve

```sh
we-minillm serve [options]
```

Options: `-model PATH` (default `<models-dir>/Qwen3-0.6B-Q4_K_M.gguf` when
present, else the newest catalog GGUF in `<models-dir>`; `WE_MINILLM_MODEL`
also overrides), `-models-dir DIR`, `-model-id ID` (default derived from the
`-model` file name, e.g. `qwen3-1.7b`), `-context N` (default 16384),
`-addr HOST:PORT` (default
`127.0.0.1:11435` — a fixed loopback port so `we` can detect a running
server; `127.0.0.1:0` selects an ephemeral port). Only loopback addresses
(`127.0.0.1`, `::1`, `localhost`) are accepted; any other address is
rejected at startup. The first stdout line is `listening on
http://127.0.0.1:PORT`.

Other commands: `we-minillm version`, `we-minillm help`.

## HTTP API

Loopback-only, OpenAI-compatible:

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/v1/chat/completions` | chat completion, streaming (SSE) and non-streaming |
| `GET` | `/v1/models` | served model list (model object includes `context_window`) |
| `GET` | `/v1/models/{id}` | one model descriptor |
| `GET` | `/healthz` | liveness probe |

One generation runs at a time; concurrent requests wait or fail with a clear
error. No API key is required (loopback only, no authentication). The model id
`minillm` is accepted as an alias of the served model in
`POST /v1/chat/completions` and `GET /v1/models/minillm`; any other unknown id
remains `404 model_not_found`.

## Integration with `we`

Zero-config fallback when `models.yaml` has no models (loopback only;
Ollama/llama.cpp sources register the provider `local`, `we-minillm` sources
register the runtime pseudo-model `we/minillm`):

- `WE_LOCAL_LLM` — mode: `auto` (default), `off`, `ollama`, `llamacpp`,
  `minillm`.
- `WE_OLLAMA_URL` — Ollama base URL to probe (default
  `http://127.0.0.1:11434`).
- `WE_LLAMACPP_URL` — OpenAI-compatible base URL to probe (default
  `http://127.0.0.1:8080/v1`).
- `WE_MINILLM_URL` — loopback URL of a running `we-minillm` to probe before
  spawning (default `http://127.0.0.1:11435`); a server answering
  `/v1/models` with `owned_by: we-minillm` is reused without starting
  another process.
- `WE_MINILLM_BIN` — path to `we-minillm` (default: next to the `we`
  executable, then `PATH`).
- `WE_MINILLM_MODEL` — weights path (default: the newest catalog `*.gguf` in
  `<agentDir>/models` or `~/.we/models`, including `Qwen3-0.6B-Q4_K_M.gguf`,
  `Qwen3-1.7B-Q4_K_M.gguf`, `Qwen3-4B-Q4_K_M.gguf`).

When the fallback source is `we-minillm` (a running server or a spawned child),
`we` registers the runtime pseudo-model `we/minillm` and sets an empty
`default-model` to `we/minillm`; Ollama and llama.cpp sources keep the
provider `local/<model>`.

## Runtime pseudo-model `we/minillm`

`we/minillm` is a runtime-only pseudo-model (provider `we`, model `minillm`,
API `openai-completions`, base URL = loopback `WE_MINILLM_URL` + `/v1`,
context 16384 by default — the running server's `context_window` or the
`/minillm -c`/`--minillm-context` override, no tool calls). It lives only in
process memory
(`config.RuntimeProviders`): it is never written to `models.yaml`, never
listed by `ListModels`, `/model`, `/models` or `we models list`, and the
provider name `we` is reserved in `models.yaml` (validation error). It is
registered only while `we-minillm` is actually available: a running server
(probe `GET <WE_MINILLM_URL>/v1/models` with `owned_by: we-minillm`) or a
startable one (binary `WE_MINILLM_BIN` / next to `we` / in `PATH` plus the
weights).

```sh
we minillm              # availability status: exit 0 available, 1 unavailable, 2 usage
we run --minillm "..."  # explicit selection of we/minillm regardless of models.yaml
we tui --minillm        # same for the TUI
we run --minillm --minillm-full --minillm-context 16384 "..."
```

- TUI `/minillm [on|status|off] [-c N|--context N] [--full]`: `on` or no
  arguments ensures availability (probe or spawn `we-minillm serve` with the
  requested context), registers the runtime provider in the session config
  and switches the active session model to `we/minillm` (`model_select`);
  `status` reports availability without starting a process; `off` returns to
  the configured default model. The command never writes `models.yaml` or
  `last-model` and never adds `we/minillm` to `/model`, `/models` or
  `we models list`.
- **Compact prompt profile by default.** While `we/minillm` is active, `we`
  does not send project `AGENTS.md`/`CLAUDE.md` instructions, the skill
  catalog or tool schemas; the compact system prompt fits a 16K context. Use
  `/minillm --full` or `--minillm-full` to restore the full prompt (AGENTS.md,
  skills, tools), and `-c N`/`--minillm-context N` (512..32768) to change the
  serving context window.
- **Download only with consent.** When the `we-minillm` binary is present but
  the weights are missing, `/minillm` asks `y/N` (y downloads the default
  qwen3-0.6b, a number downloads a larger catalog model, n skips); the first
  `we tui` launch with an empty `models.yaml` asks the same question once.
  Non-interactive `we run` never downloads the weights.
- `WE_LOCAL_LLM=off` disables only the automatic zero-config fallback;
  `/minillm`, `we minillm` and `--minillm` remain usable.
- An unavailable selection is an error with exit code 2:
  `we run: we/minillm is not available: ...` (or `we tui: ...`).
- Lifecycle: a spawned child `we-minillm` is terminated with `we`; an already
  running `we-minillm` is reused and not stopped; `we run --preview-request
  --minillm` does not spawn a process; subagents and `/config reload` keep
  resolving `we/minillm` while it is active.

`make install` now builds `we-minillm` (`build-minillm`) and installs
`bin/we-minillm` to `$(BINDIR)/we-minillm`; `make uninstall` removes it
(Linux only; `we-minillm` stays out of the Windows cross-build targets).

## Ограничения и остатки

- Только Linux (CPU, `CGO_ENABLED=0`): сборка под Windows/macOS не
  поддерживается из-за `syscall.Mmap`/`purego.Dlopen` в `golem`.
- Качество 0.6B-модели ограничено: tool-calls нет, полный профиль промпта
  (`--full`) в 16K-окно может не поместиться.
- Один слот генерации: параллельные запросы ждут очереди.
- Веса берутся с зеркала Hugging Face (`unsloth/Qwen3-*-GGUF`) и в
  репозиторий/бинарник не входят; при недоступности зеркала — ручная
  загрузка с проверкой SHA-256.
- Остатки/SKIP: реальный `make install` от root не проверялся (нужен
  root); веса 1.7B и 4B не скачивались (проверен только 0.6B); ждут
  независимого ревью (AGENT-REVIEW) и приёмки Автором.

## Test

```sh
make test-minillm
```

## Licenses

- `github.com/ThiraSoft/golem` v0.58.2 — MIT (pure-Go GGUF inference).
- Qwen3-0.6B, Qwen3-1.7B and Qwen3-4B model weights — Apache-2.0.
- Transitive dependencies and the full registry: `pkg/EXTERNAL.md` in the
  repository root.
