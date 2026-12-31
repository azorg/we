# Реестр внешних модулей и локальных пакетов (we)

| Поле | Значение |
|---|---|
| Файл | `pkg/EXTERNAL.md` |
| Дата | 2026-12-30 |
| Владелец | Автор |
| Область | полный перечень зависимостей |
| Основание | REGULATION §2.10 |
| Проверка | `make check-external` |

Нормативный реестр проекта на Go: **единственный источник истины** о
внешних модулях и о том, почему локальные пакеты остаются локальными.
Заполняется вместе с `go.mod`; меняется в том же изменении.

## 1. Правило

1.1. Каждая прямая зависимость `go.mod` (и каждый `replace`) должна быть
описана в §2/§3: модуль, версия, что берём, зачем, где используется.
1.2. Локальную копию пакета из внешнего модуля заводить нельзя:
дубликат даёт два несовместимых типа с одинаковым именем.
1.3. Форк должен иметь причину, отметку «форк от», план обновления и
ответственного (§3).
1.4. Добавление/смена/удаление зависимости — CR/решение Автора: версия,
лицензия, влияние на сборку и размер, обновление реестра.
1.5. Реестр без записи о зависимости = дефект: `make check-external`
падает (незарегистрированная прямая зависимость).

## 2. Внешние модули

| Модуль | Версия | Что берём | Зачем | Где |
|---|---|---|---|---|
| `github.com/clipperhouse/displaywidth` | v0.11.0 | MIT, измерение графем | единая геометрия терминала, ADR-0050 | `internal/linewrap`, `pkg/textwidth` |
| `github.com/clipperhouse/uax14` | v0.1.0 | MIT, UAX #14 | границы переносов без словарей, ADR-0050 | `internal/linewrap` |
| `github.com/clipperhouse/uax29/v2` | v2.7.0 | MIT, UAX #29 | косвенная (displaywidth) | — |
| `github.com/azorg/xlog` | v1.5.0 | логгер/ротация | штатный логгер (`D-12`) | `internal/log` |
| `github.com/azorg/cterm` | v0.0.8 | `pkg/yconf` (YAML/JSON с комментариями/миграцией) | конфигурация (`D-12`) | `internal/config` |
| `github.com/goccy/go-yaml` | v1.19.2 | YAML-сериализация | yconf и YAML-хранилища `auth.yaml`/`permissions.yaml` (`D-26`) | `internal/config`, `internal/perm` |
| `go.yaml.in/yaml/v3` | v3.0.6 | YAML-дерево | косвенная (yconf) | — |
| `gopkg.in/natefinch/lumberjack.v2` | v2.2.1 | ротация логов | косвенная (xlog) | — |
| `github.com/yuin/gopher-lua` | v1.1.2 | встроенный Lua 5.1 VM | Lua-рантайм расширений (`D-33`, `SPEC-D` §5.9) | `pkg/ext` |
| `github.com/coder/websocket` | v1.8.17 | ISC, WebSocket-клиент/сервер (RFC 6455) | `we.ws.connect` и WS-маршруты `we.http.serve` (`ADR-0063`, `REQ-EXT-066`); pure Go, адаптация транспорта из наработок `cnet/conn/link/scheme/ws` | `pkg/ext/lua_ws.go`, `pkg/ext/lua_http.go`, `internal/cmd/ext_host.go` |
| `zombiezen.com/go/sqlite` | v1.4.2 | ISC, обёртка SQLite с `SetAuthorizer`/`SetDefensive`/`SetInterrupt`/`Limit` | изолированные SQLite-базы Lua-расширений (`ADR-0059`, `REQ-EXT-062`); многоязычный индекс (`D-279`, `REQ-IDX-010`, план); pure Go, `CGO_ENABLED=0` | `internal/cmd/ext_db.go`, `internal/idx` (план) |
| `modernc.org/sqlite` | v1.64.0 | BSD-3-Clause, транспилированный SQLite 3.54.1 (public domain) | транзитивно через `zombiezen.com/go/sqlite` | `internal/cmd/ext_db.go`, `internal/idx` (план) |
| `modernc.org/libc` | v1.83.6 | BSD-3-Clause | транзитивно (modernc sqlite) | — |
| `modernc.org/mathutil` | v1.7.1 | BSD-3-Clause | транзитивно (modernc sqlite) | — |
| `modernc.org/memory` | v1.13.2 | BSD-3-Clause | транзитивно (modernc sqlite) | — |
| `golang.org/x/sys` | v0.51.0 | BSD-3-Clause | транзитивно (modernc sqlite) | — |
| `golang.org/x/tools` | v0.54.0 | BSD-3-Clause | транзитивно (modernc libc) | — |
| `github.com/google/uuid` | v1.6.0 | BSD-3-Clause | транзитивно (modernc sqlite) | — |
| `github.com/dustin/go-humanize` | v1.1.0 | MIT | транзитивно (modernc sqlite) | — |
| `github.com/mattn/go-isatty` | v0.0.24 | MIT | транзитивно (modernc sqlite) | — |
| `github.com/ncruces/go-strftime` | v1.3.0 | MIT | транзитивно (modernc sqlite) | — |
| `github.com/remyoudompheng/bigfft` | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause | транзитивно (modernc sqlite) | — |
| `github.com/ThiraSoft/golem` | v0.58.2 | MIT, pure-Go CPU-инференс GGUF (токенизация, загрузка GGUF, сэмплирование, чат-шаблоны) | компактная локальная модель на CPU без CGO; только отдельный модуль `minillm/` (`github.com/azorg/we-minillm`), в корневой `go.mod` не входит | `minillm/backend` |
| `github.com/ebitengine/purego` | v0.10.0 | Apache-2.0, вызовы dlopen/dlsym без CGO | транзитивно (golem); из-за `purego.Dlopen`/`syscall.Munmap` `we-minillm` не кросс-собирается под Windows | — |
| `github.com/hajimehoshi/go-mp3` | v0.3.4 | Apache-2.0, декодер MP3 | транзитивно (golem, аудио) | — |
| `github.com/icza/bitio` | v1.1.0 | Apache-2.0, побитовое чтение | транзитивно (golem) | — |
| `github.com/mewkiz/flac` | v1.0.14 | Unlicense (public domain), декодер FLAC | транзитивно (golem, аудио) | — |
| `github.com/mewkiz/pkg` | v0.0.0-20250417130911-3f050ff8c56d | Unlicense (public domain) | транзитивно (flac) | — |
| `github.com/mewpkg/term` | v0.0.0-20241026122259-37a80af23985 | Unlicense (public domain) | транзитивно (flac) | — |
| `golang.org/x/image` | v0.28.0 | BSD-3-Clause | транзитивно (golem) | — |

Подключённые внешние модули (D-12; внешние модули — осознанный минимум):
- `github.com/azorg/xlog` v1.5.0 — журналирование (штатный логгер, `D-12`);
- `github.com/azorg/cterm` v0.0.8 — используется `pkg/yconf` для
  YAML/JSON-конфигурации с комментариями и миграцией (импорт только
  нужных пакетов, без Fyne);
- `github.com/goccy/go-yaml` v1.19.2 — YAML (в т.ч. напрямую для
  `auth.yaml`/`permissions.yaml`, `D-26`);
- `go.yaml.in/yaml/v3` v3.0.6 — зависимость yconf (косвенная);
- `gopkg.in/natefinch/lumberjack.v2` v2.2.1 — ротация логов xlog
  (косвенная);
- `github.com/yuin/gopher-lua` v1.1.2 — чистый Go Lua 5.1 VM для
  in-process рантайма расширений (`D-33`);
- `zombiezen.com/go/sqlite` v1.4.2 и `modernc.org/sqlite` v1.64.0 —
  pure-Go SQLite для изолированных баз Lua-расширений (`ADR-0059`):
  без CGO, статическая сборка, authorizer; подробности и сравнение —
  `doc/ai/research/0028.sqlite-extension-api.md`.
- Известное ограничение `gopher-lua` v1.1.2: дефект множественного присваивания (upstream issue #440, PR #560); в наших Lua-скриптах применять обходной путь D-284 (явная временная переменная/раздельные присваивания), см. BUG-0162.

Отдельный модуль `minillm/` (`github.com/azorg/we-minillm`, исполняемый
файл `we-minillm`, сборка `make build-minillm`):
- единственная прямая зависимость — `github.com/ThiraSoft/golem` v0.58.2
  (MIT, pure-Go CPU-инференс GGUF); транзитивные — `ebitengine/purego`
  v0.10.0 (Apache-2.0), `hajimehoshi/go-mp3` v0.3.4 (Apache-2.0),
  `icza/bitio` v1.1.0 (Apache-2.0), `mewkiz/flac` v1.0.14,
  `mewkiz/pkg` и `mewpkg/term` (Unlicense), `golang.org/x/image` v0.28.0
  (BSD-3-Clause). В корневой `go.mod` они не входят; `make check-external`
  читает только корневой `go.mod` (лишние строки реестра не мешают);
- веса модели в репозиторий и исполняемый файл не входят: Qwen3-0.6B Q4_K_M
  (лицензия весов Apache-2.0) скачивается командой `we-minillm download` в
  `~/.we/models` с зеркала
  https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q4_K_M.gguf;
- только Linux: `syscall.Munmap` и `purego.Dlopen` не дают кросс-сборку
  Windows (`build-windows` минует `minillm/`).

Планируемые к обоснованию в SPEC (подключать только после записи здесь):
- `golang.org/x/term` (и `github.com/creack/pty` для PTY-тестов) — для
  адаптированного CLI/REPL-слоя по мотивам `cnet/pkg/xterm` (`D-13`).

## 3. Форки и локальные правки

Пока нет.

| Модуль | Форк от | Причина | Обновление |
|---|---|---|---|
| — | — | — | — |

## 4. Локальные пакеты

Пока нет сгенерированных/локальных пакетов, похожих на внешние аналоги.

| Пакет | Почему локальный |
|---|---|
| `pkg/menu` | новый локальный публичный пакет `we` (UI-независимое ядро дерева/меню/`TAB`/`View`/`Source`/алиасов); не копия внешнего модуля, только stdlib |
| `pkg/proxy` | новый локальный публичный пакет `we` (stdlib-only): разбор/валидация и редактирование HTTP/SOCKS5 proxy URL, HTTP-транспорт и SOCKS5-клиент; SOCKS5-часть адаптирована из `cnet/pkg/proxy/socks5` (ревизия `ff43d2bd5d908f3ab5ea8395f32a034b3363a2ee`) с указанием origin, не внешний модуль и не дубль зависимости |
| `pkg/redact` (+`detect`/`transform`/`dict`) | новый локальный публичный пакет `we` (stdlib-only): шаблонная библиотека redaction (встроенная `embedded.json`, внешние YAML/JSON/TXT), правила формат-сохраняющей замены с контрольными суммами, пользовательские словари, vault в памяти (ADR-0043/ADR-0045) |

## 5. Обновление версии

5.1. После изменения: `go mod tidy`, `go build ./...`, `go vet ./...`,
точечные `go test`, `make check-external`.
5.2. Обновляется реестр (§2), проверяются лицензии и запрет дублей.
5.3. Обновление — отдельное изменение (CR), а не «попутно с фичей».

## 6. Проверка

```sh
make check-external        # или scripts/check-external.sh
```

Гейт проверяет: файл существует; каждая прямая зависимость `go.mod`
описана; `replace`-цели описаны; локальные дубли из §3/§4 отсутствуют.
