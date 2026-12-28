---
id: reference-tools
title: Референс инструментов, событий и манифеста
summary: Инструменты, события/хуки, поля манифеста, режимы прав и типы API
tags: [инструменты, события, хуки, манифест, права, reference]
---

# Референс инструментов, событий и манифеста

## Встроенные инструменты

- `bash`
- `edit`
- `find`
- `grep`
- `idx`
- `ls`
- `read`
- `web_fetch`
- `web_search`
- `write`

## События и хуки

- `after_provider_response`
- `agent_end`
- `agent_settled`
- `agent_start`
- `before_agent_start`
- `before_provider_request`
- `compact`
- `context`
- `context_with_system`
- `error`
- `finalization_fallback`
- `input`
- `message_end`
- `message_start`
- `message_update`
- `provider_recovery_proposal`
- `provider_stream_event`
- `response_presented`
- `retry`
- `retry_ready`
- `session_before_compact`
- `session_compact`
- `session_compact_failed`
- `step_checkpoint`
- `subagent_end`
- `subagent_start`
- `text_delta`
- `thinking_delta`
- `tool_call`
- `tool_call_before`
- `tool_end`
- `tool_execution_end`
- `tool_execution_start`
- `tool_execution_update`
- `tool_result`
- `tool_start`
- `turn_end`
- `turn_start`
- `usage`
- `user_message`

## Поля манифеста расширения

- `name` — Name is the extension identifier.
- `version` — Version is the SemVer version.
- `api-version` — APIVersion must be "1".
- `runtime` — Runtime is prompt, lua, go, python, mcp, or skill.
- `description` — Description is a string or {ru,en} mapping.
- `entry` — Entry is the entry file relative to the extension directory.
- `config` — Config defines typed extension settings, not host configuration.
- `logger` — Logger holds optional manifest logger hints (level, format); user settings win.
- `permissions` — Permissions lists explicit capabilities (default deny).
- `provides` — Provides lists tools/commands/hooks/providers/renderers.
- `flags` — Flags lists registered long flags.

## Режимы прав

- `chat` — по умолчанию: действия требуют разрешения
- `ask / read-all` — чтение разрешено, изменения требуют подтверждения
- `accept-edits` — правки файлов в workspace разрешены
- `full-access / all` — полный доступ без подтверждений

## Типы API провайдеров

- `anthropic-messages`
- `openai-completions`
- `google-generative-ai`
- `ollama`

