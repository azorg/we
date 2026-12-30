# we-minillm

Compact local LLM on the CPU behind an OpenAI-compatible loopback HTTP API.
It serves the default Qwen3-0.6B Q4_K_M GGUF model (weights under the
Apache-2.0 license) and downloads the weights on demand. It is a separate Go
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
we-minillm download           # Qwen3-0.6B Q4_K_M (~378 MB), verified by size and SHA-256
we-minillm download -force    # download again even when a valid model exists
```

Options: `-models-dir DIR` (default `~/.we/models`), `-force`.
Environment: `WE_MINILLM_MODELS_DIR`.

The default weights file is `~/.we/models/Qwen3-0.6B-Q4_K_M.gguf`, taken from
`https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q4_K_M.gguf`
(Apache-2.0). Weights are never stored in the repository or inside the binary.

## Serve

```sh
we-minillm serve [options]
```

Options: `-model PATH` (default `<models-dir>/Qwen3-0.6B-Q4_K_M.gguf`,
or `WE_MINILLM_MODEL`), `-models-dir DIR`, `-model-id ID` (default
`qwen3-0.6b`), `-context N` (default 8192), `-addr HOST:PORT` (default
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
| `GET` | `/v1/models` | served model list |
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
- `WE_MINILLM_MODEL` — weights path (default
  `<agentDir>/models/Qwen3-0.6B-Q4_K_M.gguf`, then
  `~/.we/models/Qwen3-0.6B-Q4_K_M.gguf`).

When the fallback source is `we-minillm` (a running server or a spawned child),
`we` registers the runtime pseudo-model `we/minillm` and sets an empty
`default-model` to `we/minillm`; Ollama and llama.cpp sources keep the
provider `local/<model>`.

## Runtime pseudo-model `we/minillm`

`we/minillm` is a runtime-only pseudo-model (provider `we`, model `minillm`,
API `openai-completions`, base URL = loopback `WE_MINILLM_URL` + `/v1`,
context 8192, no tool calls). It lives only in process memory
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
```

- TUI `/minillm [on|status|off]`: `on` or no arguments ensures availability
  (probe or spawn `we-minillm serve`), registers the runtime provider in the
  session config and switches the active session model to `we/minillm`
  (`model_select`); `status` reports availability without starting a process;
  `off` returns to the configured default model. The command never writes
  `models.yaml` or `last-model` and never adds `we/minillm` to `/model`,
  `/models` or `we models list`.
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

## Test

```sh
make test-minillm
```

## Licenses

- `github.com/ThiraSoft/golem` v0.58.2 — MIT (pure-Go GGUF inference).
- Qwen3-0.6B model weights — Apache-2.0.
- Transitive dependencies and the full registry: `pkg/EXTERNAL.md` in the
  repository root.
