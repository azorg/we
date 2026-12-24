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

## Local models and diagnostics

- Ollama: `we models provider add local --api ollama --base-url http://127.0.0.1:11434`.
- OpenAI-compatible server (llama.cpp, vLLM): `--api openai-completions` and a
  base URL with `/v1`.
- Checks: `we models list`, `we models list --json`, `we doctor`,
  `we doctor --probe-local`, `we doctor --probe-api`.
- Authorization errors never contain secrets; keys are not printed.
