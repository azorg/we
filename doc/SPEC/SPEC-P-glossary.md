# SPEC-P — Глоссарий и сокращения

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-P-glossary.md` |
| Версия | 0.0.1 |
| Дата | 2026-12-19 |
| Статус | DRAFT |

## Термины

| Термин (RU / EN) | Определение |
|---|---|
| We Extend (`we`) | лёгкий локальный ИИ-агент на Go (наш продукт/команда) |
| IDEA | информативный замысел (`IDEA.md`/PDF); не нормативный |
| SPEC | нормативные требования (`REQ/INV/AC`) проекта |
| ADR | архитектурное решение (`doc/ai/adr/NNNN`) |
| REQ / INV / AC | требование / инвариант / критерий приёмки |
| zero-config | запуск/работа без файлов конфигурации; установка = копирование бинаря в PATH (`D-18`) |
| апплет (applet) | подкоманда единого бинаря `we` (подход `cnet/internal/cmd`, `D-14`) |
| CLI/TUI | командный/полноэкранный терминальный интерфейсы к общему ядру |
| TUI-паритет pi | нескромное повторение TUI pi 1.10.0 (`SPEC-T`, `D-16`) |
| провайдер (provider) | адаптер облачной/локальной LLM (OpenAI-совместимый, Anthropic, …) |
| модель (`provider/model[:thinking]`) | идентификатор модели + уровень thinking |
| стриминг (streaming) | потоковый ответ LLM/событий |
| tool call / инструмент | вызов инструмента моделью (read/bash/edit/write/grep/find/ls) |
| сессия (session) | сохранённая история диалога/действий (JSONL) |
| compaction | сжатие контекста сессии (сводка) |
| ветвление/tree/fork | дерево сообщений/сессий, форк сессии |
| расширение (extension) | prompt/MCP/skill/Go/Lua/Python-модуль с манифестом |
| манифест (manifest) | описание расширения: api_version/runtime/permissions/entry |
| capability-API | единый API возможностей для расширений/инструментов |
| permission / capability | разрешение (fs/net/exec/secrets/model/tools/limits) |
| рантайм (runtime) | исполнение расширения: prompt/MCP/skill/Lua/Go/Python |
| `.we-pack` | формат пакета/обмена расширениями (tar.gz/zip + манифест + SHA) |
| MCP | Model Context Protocol (stdio/HTTP/OAuth, tools/exposure) |
| skill (`SKILL.md`) | переносимый навык-инструкция с frontmatter |
| prompt template | шаблон промпта/команды (Markdown) |
| субагент / оркестрация | дочерний агент/роль и управление несколькими LLM (облако+локально) |
| permission-режим | ask / accept-edits / full-access (MVP); plan/auto-review — OPEN |
| trust (project trust) | решение о доверии проектным `.we/`-ресурсам |
| doctor | диагностика конфигурации/провайдеров/расширений без секретов |
| паритет (parity) | соответствие функций/команд/расширений pi/opencode по матрице |
| `ai-rnd` | внешний регламент/каркас ИИ-разработки (пилот `we`, `D-06`) |
| `xlog`/`yconf` | штатные компоненты логирования/конфигурации (`D-12`) |
| audit / квитанции | журнал решений/действий `~/.we/audit/audit.jsonl` с digest аргументов (без секретов) |
| snapshot | снимок файла до write/edit (`~/.we/snapshots/<id>/`) с `we snapshot restore` |
| managed policy | внешняя политика `/etc/we/policy.yaml` (`WE_MANAGED_POLICY`), перекрывает пользовательские правила (`ADR-0013`) |
| UIHost / UI-API | мост TUI для расширений: notify/status/widgets/header/footer/working/диалоги |
| limits | секция конфигурации лимитов времени/вывода/памяти/процессов/сессии/параллелизма |
| hook | обработчик события расширения или `tool-call-before` managed policy (fail-closed) |

## Сокращения

MCP, ADR, TUI, CLI, LLM, API, JSON/JSONL, YAML, RPC, SSE, PTY, OAuth,
SemVer, RFC, CI, QA, UX, i18n, RU/EN.
