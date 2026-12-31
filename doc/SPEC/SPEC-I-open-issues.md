# SPEC-I — Открытые вопросы, решения, остатки

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-I-open-issues.md` |
| Версия | 0.0.2 |
| Дата | 2026-12-19 |
| Статус | ACTIVE |

## OPEN-вопросы

| ID | Вопрос | Влияние | Владелец | Пересмотр |
|---|---|---|---|---|
| `OPEN-01` | Sandbox ОС (Landlock/seccomp/WS) для инструментов/расширений — ЗАКРЫТ 2026-12-31 (`D-317`): Linux-песочница bubblewrap реализована (`internal/tools/sandbox.go`, `REQ-SEC-040`, ADR-0013, `require-sandbox` fail-closed); отдельные Landlock/seccomp в 0.0.2 не требуются; macOS — не цель проекта; Windows-песочница перенесена в `PLAN-0121`/`BL-0001` | безопасность | Автор | 0.0.2 |
| `OPEN-02` | Точный JSON-RPC-контракт Go/Python-рантаймов (методы/потоки/лимиты) — ЗАКРЫТ 2026-12-21: JSON-RPC 2.0 stdio реализован (`initialize`/`register`/`invoke`/`event`/`shutdown`, лимиты/таймауты), `SPEC-D` §5.9, `pkg/ext/runtime.go`, тесты `runtime_test.go` | расширения | AI | этап 3 |
| `OPEN-03` | SQLite для сессий/истории: нужен ли в MVP или после — ЗАКРЫТ 2026-12-21 (`D-107`): в 0.0.1 достаточно JSONL (экспорт/импорт обязателен), SQLite — после MVP при необходимости | данные | Автор | этап 2 |
| `OPEN-04` | Перечень провайдеров MVP/OAuth (кроме OpenAI-compat + Anthropic) — ЗАКРЫТ 2026-12-19: `D-51` (API-key/env в 0.0.1, MCP OAuth по `D-35` в PLAN-0053, LLM OAuth отложен) | LLM | Автор | 0.0.1 |
| `OPEN-05` | `cterm/pkg/vt` как встроенный терминальный просмотр | TUI/терминал | AI | после MVP |
| `OPEN-06` | `/share`, `/bug`, `/llama` (pi-специфика/внешние сервисы) — ЗАКРЫТ 2026-12-19: `D-49` (`/share`,`/bug` вне 0.0.1; `/llama` не клонируется) | TUI/CLI | Автор | 0.0.1 |
| `OPEN-07` | Доступность: экранные дикторы/мышь/изображения по терминалам | UX | AI/Автор | этап 2–5 |
| `OPEN-08` | Визуальные темы/цвета/шрифты: точное сравнение с pi — 2026-12-21: запрос палитры OSC 10/11/4/2031, automatic-тема, dim и полный набор токенов SPEC-T §5.10 реализованы (S3); остаётся визуальное ревью оттенков | TUI | AI/Автор | этап 2 |
| `OPEN-09` | Выбор pure-Go TUI-библиотеки для fullscreen — ЗАКРЫТ 2026-12-21: выбран собственный stdlib-рендер `internal/tui` (без внешней TUI-библиотеки), ADR-0006/PLAN-0006/0052 | TUI/зависимости | Автор/AI | этап 2 |
| `OPEN-10` | Перевод SPEC/IDEA на английский | документация | Автор | отложено (`D-11`) |
| `OPEN-11` | Авто-роутинг моделей (малая локальная/большая облачная) — ЗАКРЫТ 2026-12-19: `D-50` (отложен после 0.0.1; явный выбор модели; hook/virtual-model — позже) | LLM/оркестрация | Автор | после 0.0.1 |
| `OPEN-12` | Масштаб субагентов/лимиты/параллелизм | агент | Автор | этап 4 |
| `OPEN-13` | Каталог/репозиторий расширений (индекс/поиск) — ЗАКРЫТ 2026-12-19: `D-48` (0.0.1: `.we-pack` + optional Ed25519 + review-hash + локальный индекс; хостинг каталога позже) | сообщество | Автор | 0.0.1 |
| `OPEN-14` | Windows-терминал/PTY/ConPTY и клавиши: профили `REQ-E-013` определены, нативная приёмка `AC-WIN-01` отложена; пока сборка + Wine smoke (SKIP без wine) | планы/переносимость | AI | после 0.0.1 |
| `OPEN-15` | Права/политики сверх ask/accept-edits/full-access (plan/auto-review) | безопасность | Автор | после MVP |
| `OPEN-16` | Терминальные возможности TUI: inline-изображения (Kitty/iTerm2), LaTeX/Mermaid, выделение/буфер/OSC 8, IME/клавиатурные протоколы (Kitty/modifyOtherKeys) — 2026-12-21: выделение/copy-on-select, OSC 8, OSC 133, Kitty+modifyOtherKeys, IME-маркер и текстовый LaTeX/Mermaid fallback реализованы (S3); 2026-12-22 (стендовые проверки `TD-027`, `QA-0064`): fallback подтверждён живьём — LaTeX/Mermaid выводятся как `[<lang> text fallback]` + исходный текст, inline-изображения не реализованы (метка `@path` + LLM image-блок, ключи `terminal.show-images/image-width-cells/images` — только схема конфигурации, графических escape нет), tmux `UI-079`; **2026-12-22 (решение Автора A, `D-148`, `PLAN-0099`): `OPEN-16` закрывается в 0.0.1 тремя срезами; S1 (inline-изображения) — ВЫПОЛНЕНО**: детект возможностей по окружению (pi-матрица; tmux/screen → выключено), Kitty graphics (`ESC _G`, чанки base64, `c=`/`r=`/`i=`) и iTerm2 (`ESC ]1337;File=inline=1;…`), запрос геометрии ячейки `CSI 16 t` (умолч. 9x18 px), ключи `terminal.show-images`/`image-width-cells`/`images` управляют рантаймом (`D-134` закрыт), при недоступности — метка `[image <mime>]` без графических escape, `SPEC-T` §5.12; тесты `internal/tui/terminal_image_test.go`, tmux `UI-083`, PTY `inline-images`; **S2 (Unicode-рендер LaTeX) — ВЫПОЛНЕНО**: `pkg/latex` (порт `pi-tui/dist/latex.js`, MIT-атрибуция) и интеграция `pkg/markdown` по семантике pi (`$...$`/`\(...\)`/`$$...$$`/`\[...]`, fallback исходным текстом при ошибке/ширине, fenced — код, без нового ключа `markdown.latex`), рендер в user/assistant, tmux `UI-084`, `SPEC-T` §5.13; **S3 (Unicode-рендер Mermaid) — ВЫПОЛНЕНО (2026-12-22)**: «Рендер Mermaid» (`lovely-mermaid` (pi, TS) — исследование рынка Go-рендереров 2026-12-22, ни один не покрывает паритет; полный порт `lovely-mermaid` 1.10.0/0.3.3 (Apache-2.0, копирайт в `pkg/mermaid/doc.go`/`PROVENANCE.md`) в `pkg/mermaid` без внешних зависимостей: 9 семейств (flowchart/graph+subgraph, sequence, class, state, ER, pie, mindmap, timeline, gitGraph), общие слои statements/canvas/labels/width/sourceBox/class-style/ANSI, best-effort парсинг с `Warnings`, лимиты 128 узлов/512 рёбер·событий·коммитов/24 групп/8 members, границы входа/выхода, 300+ эталонных фикстур `lovely-mermaid` и `FuzzRender`), интеграция `pkg/markdown` (`markdown.mermaid` `off|final|streaming`, умолч. `streaming`; `off` → `[mermaid text fallback]` + исходный код, `final` — только закрытые блоки вне стриминга, `streaming` — и незакрытые; завершённые диаграммы с предупреждениями не рендерятся (строка `Mermaid diagram not rendered: …`), ширина/ошибка → существующий fallback; роль-цвета и `classDef`/OSC 8 в цветном режиме, plain/`NO_COLOR` безопасен), TUI user/assistant/итоговые сводки (thinking — сырой), live-сегменты стриминга рендерят частичную диаграмму в режиме `streaming`; тесты `pkg/mermaid/*_test.go` (+`FuzzRender`), `pkg/markdown/mermaid_test.go`, `internal/tui/mermaid_test.go`, tmux `UI-085` (арт в 80 колонках; `markdown.mermaid off` → fallback; `UI-079` с `mermaid: off` сохраняет fallback), `SPEC-T` §5.14, `QA-0067`; **`OPEN-16` ЗАКРЫТ** (S1–S3 в 0.0.1; ограничение `D-143` по реальным терминалам Kitty/iTerm2 сохраняется, пересмотр 2027-01-22) | TUI/терминал | AI/Автор | этап 2–5 / 2027-01-22 |
| `OPEN-17` | Подтвердить сохранение отличий `we` от pi 1.10.0: подписи футера (`D-42/D-44`), режим полосы прокрутки (`always` vs `auto`), `/help` как we-расширение — ЗАКРЫТ 2026-12-19: `D-49` (сохранены; `auto|hidden` доступны настройкой); 2026-12-22: отличия подтверждены стендовыми проверками `TD-027` (tmux `UI-079..UI-081`, `QA-0064`) — без изменений | TUI | Автор | 0.0.1 |
| `OPEN-18` | Динамические тарифы peak/off-peak по UTC, реальная телеметрия энергии GPU/CPU (NVML/RAPL/DCGM/ваттметр), раздельные J/token для prefill/decode и автообновление цен | стоимость/энергия | Автор/AI | после коридорного теста 0.0.1 |

## Решения

Краткие записи — `doc/ai/quality/DECISIONS.md` (`D-01`..`D-18`), ADR —
`doc/ai/adr/0001..0006`; конфликты решаются фактами → SPEC → решением
Автора → уроком, а не отключением гейтов.

## Остатки/диспозиция

- SPEC 0.0.1 — ACTIVE (утверждено Автором 2026-12-23, D-214).
- Код/тесты этапа 2–3 ведутся; трассировка и остатки — PLAN-0050–0057,
  `TODO.md`, `doc/ai/debt/TECH-DEBT.md`.
- Закрытые вопросы `OPEN-04/06/11/13/17` — решения `D-48..D-51` (см.
  `DECISIONS.md`); остальные `OPEN-*` заводятся в `TODO.md`/планах.
- `OPEN-01` (2026-12-31): закрыт решением Автора `D-317` — Linux-песочница
  bubblewrap реализована (`internal/tools/sandbox.go`, `REQ-SEC-040`,
  ADR-0013), отдельные Landlock/seccomp в 0.0.2 не требуются, macOS — не
  цель проекта, Windows-песочница входит в `PLAN-0121`/`BL-0001`.
- `OPEN-16` (2026-12-22): fallback rich-рендера и изображений проверен
  живьём (`doc/ai/qa/0064.terminal-stand-checks.md`); решение Автора A
  (`D-148`): вопрос закрыт в 0.0.1 тремя срезами — S1
  (inline-изображения) ВЫПОЛНЕНО (`PLAN-0099`, `SPEC-T` §5.12, tmux
  `UI-083`, PTY `inline-images`), S2 (LaTeX) ВЫПОЛНЕНО (`SPEC-T` §5.13,
  tmux `UI-084`), S3 (Mermaid) ВЫПОЛНЕНО (`pkg/mermaid`, `SPEC-T` §5.14,
  tmux `UI-085`, `QA-0067` (`doc/ai/qa/0067.terminal-rich-render.md`)); `OPEN-16`
  ЗАКРЫТ; недостижимые на стенде пункты (Kitty/iTerm2, Windows/WSL,
  браузерный OAuth, медленная SSH-линия) — `D-143` (пересмотр 2027-01-22).
