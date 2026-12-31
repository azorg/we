---
id: models
title: Models, providers and cost
summary: Connecting cloud and local models, keys, pricing, energy, proxy
tags: [models, providers, llm, cost, energy, proxy, keys]
---

# Models, providers and cost

## API types and setup paths

Supported APIs: `anthropic-messages`, `openai-completions`,
`google-generative-ai`, `ollama` (local server). A model reference is
`<provider>/<model>[:thinking]`. Three setup paths:

1. **TUI wizard:** `/models` — provider, API, base URL, model, key (hidden),
   prices and capabilities, availability probe, default model.
2. **CLI commands:**
   ```bash
   we models provider add local --api openai-completions --base-url http://127.0.0.1:8000/v1
   we models model add local qwen --tools --context-window 128K
   echo "$KEY" | we auth set --provider local --api-key-stdin
   we models default-model local/qwen
   we doctor --probe-local
   ```
3. **Files:** provider and model in `~/.we/models.yaml`, key in
   `~/.we/auth.yaml` (0600) or a provider environment variable
   (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`/`GEMINI_API_KEY`).

## Default model and thinking

- `we models default-model <reference>`; selectors `last`, `default`, `auto`.
- `WE_PROVIDER` and `WE_MODEL` override selection; `WE_BASE_URL` sets the URL.
- Thinking level: `/thinking <level>` or a `:thinking` reference suffix; levels
  `off`, `minimal`, `low`, `medium`, `high`, `max`.
- In a session `/model` switches only the active model and keeps
  `default-model` unchanged.

## Cost, energy and calibration

- Model tariffs: `input-cost`, `output-cost`, `cache-*`, `currency`; set with
  `we models model edit` or the wizard.
- Local model energy: `power-watts`, `energy-price-kwh`, `energy-j-per-token`;
  `we models calibrate` measures J/token.
- The footer shows `used% / total` context, cost and session tokens.

## Proxy and TLS

- HTTP/SOCKS5 proxy: globally `http-proxy`, per provider
  `providers.<name>.proxy`, per model
  `providers.<name>.models.<model>.proxy`; precedence model > provider >
  global. Format `http://[user:pass@]host[:port]` (default port 3128) or
  `socks5://...` (port 1080).
- For a self-signed gateway — explicit opt-in `tls-insecure` on the provider
  or model (false by default); warning in the log and `we doctor`.

## Zero-config local model

When `~/.we/models.yaml` has no configured models, `we` picks a local LLM on
loopback:

1. Ollama — probes `GET /api/tags` on `WE_OLLAMA_URL` (default
   `http://127.0.0.1:11434`).
2. OpenAI-compatible server (llama.cpp) — probes `GET /v1/models` on
   `WE_LLAMACPP_URL` (default `http://127.0.0.1:8080/v1`).
3. A running `we-minillm` — probes `GET /v1/models` on `WE_MINILLM_URL`
   (default `http://127.0.0.1:11435`); a server answering with
   `owned_by: we-minillm` is reused as the runtime pseudo-model
   `we/minillm` and no second process is started.
4. `we-minillm serve` — spawned as a child process only when `we-minillm` is
   not running, the `we-minillm` executable (`WE_MINILLM_BIN`, next to `we`
   or in `PATH`) and the weights `WE_MINILLM_MODEL`, or the newest catalog
   `*.gguf` in `<agentDir>/models` / `~/.we/models` (`Qwen3-0.6B-Q4_K_M.gguf`,
   `Qwen3-1.7B-Q4_K_M.gguf`, `Qwen3-4B-Q4_K_M.gguf`), exist.

`WE_LOCAL_LLM` selects the mode: `auto` (default), `off` (disable the
automatic fallback), `ollama`, `llamacpp`, `minillm`. Only loopback
addresses are probed. The `we-minillm` source gives the runtime
pseudo-model `we/minillm` (an empty `default-model` is filled with
`we/minillm`); Ollama and llama.cpp give the provider `local/<model>`.

### Explicit choice of `we/minillm`

The runtime pseudo-model `we/minillm` (provider `we`, API
`openai-completions`, context 16384 by default) lives only in process
memory: it is never written to `models.yaml` and never appears in `/model`,
`/models` or `we models list`; the provider name `we` is reserved in
`models.yaml`. The pseudo-model resolves only while `we-minillm` is
available (already running or startable from the executable file and the weights).

```bash
we minillm               # availability of we/minillm (exit 0/1)
we run --minillm "..."   # explicitly select we/minillm
we tui --minillm         # explicitly select we/minillm in the TUI
we run --minillm --minillm-full --minillm-context 16384 "..."
```

- `/minillm [on|status|off] [-c N|--context N] [--full]` in the TUI: `on` (or
  no arguments) activates `we/minillm` in the current session, `status`
  reports availability without starting a process, `off` returns to the
  configured model; `models.yaml` and `last-model` are not modified.
- Compact prompt profile by default: for `we/minillm` no `AGENTS.md`/`CLAUDE.md`,
  skill catalog or tool schemas are sent; instead the prompt includes a short
  bilingual we self-help reference with cloud model setup commands and
  `we handbook`; `--full` or `--minillm-full` restores the full prompt; the
  context window is `-c N` / `--minillm-context N` (512..32768, default 16384).
- Download only with consent: `/minillm` without weights and the first
  `we tui` launch with an empty `models.yaml` ask `y/N` (y — the default
  model, 2/3 — `qwen3-1.7b`/`qwen3-4b`, n — skip); `we run` never downloads.
- `WE_LOCAL_LLM=off` disables only the automatic fallback: explicit
  `/minillm`, `we minillm` and `--minillm` keep working.
- `we-minillm` accepts `minillm` as a model alias
  (`/v1/chat/completions`, `/v1/models/minillm`); `/v1/models` includes
  `context_window`.
- `make install` builds and installs `we-minillm` next to `we`
  (`make uninstall` removes it, Linux only).

```bash
make build-minillm                  # bin/we-minillm (separate module, Linux only)
we-minillm models                   # catalog: qwen3-0.6b, qwen3-1.7b, qwen3-4b
we-minillm download                 # Qwen3-0.6B Q4_K_M weights (Apache-2.0) to ~/.we/models
we-minillm download -model qwen3-1.7b
we-minillm serve                    # OpenAI-compatible API on 127.0.0.1, context 16384
```

`we-minillm download` prints the source URL, size, SHA-256 and target path;
on failure it prints the same information with manual download instructions
(`curl`/`wget`, optionally via a proxy, `sha256sum` check).

## Local models and diagnostics

- Ollama: `we models provider add local --api ollama --base-url http://127.0.0.1:11434`.
- OpenAI-compatible server (llama.cpp, vLLM): `--api openai-completions` and a
  base URL with `/v1`.
- Checks: `we models list`, `we models list --json`, `we doctor`,
  `we doctor --probe-local`, `we doctor --probe-api`.
- Authorization errors never contain secrets; keys are not printed.
