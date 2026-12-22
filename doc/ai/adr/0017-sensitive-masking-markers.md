# ADR-0017: Inline-маркеры маскирования, escaping и стиль подстановки

| Поле | Значение |
|---|---|
| Номер | ADR-0017 |
| Файл | `doc/ai/adr/0017-sensitive-masking-markers.md` |
| Дата | 2026-12-20 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО (решение Автора/указание 2026-12-20) |
| Решение | `D-71` |
| Область | `internal/redact`, `internal/config`, `internal/core`, `internal/cmd`, `internal/tui`, `FAQ.md`, `FEATURES.md`, `IDEA.md`, SPEC |
| Заменяет | дополняет ADR-0010 (не заменяет) |
| Заменён | — |
| Основание | требование Автора 2026-12-20; research 0008; план 0005 этап 2; `REQ-SEC-044..047`, `AC-SEC-03` |
| Согласовано | Автор, 2026-12-20 |

## 1. Контекст

1.1. Обратимое маскирование секретов/PII перед LLM — установившаяся
DLP-практика (Presidio, LLM Guard, Google DLP, Azure PII), но у
терминальных агентов (pi/opencode/Claude Code) встроенного обратимого
слоя нет; Codewhale делает только необратимый credential masking
(research 0008). Для `we` это собственная функция, включённая по
умолчанию.

1.2. Автору нужно явно помечать в промпте значение, которое нельзя
отправлять облачному провайдеру (логин/пароль прокси, токен, JWT,
номер телефона, email, путь и т.п.), получать обратимую подмену в
запросе и исходное значение в ответе/перед tool calls. Маркеры,
скобки и escape-символ должны настраиваться; сам маркер должен уметь
передаваться буквально (экранирование), не ломая Rust-код (`#[...]`),
шаблоны (`{{...}}`), Ruby/Sass (`#{...}`), JSON и обычный код.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Только авто-детекторы + конфиг `tags` (как Presidio/LLM Guard) | привычно DLP; нет коллизий с кодом | нельзя явно пометить нестандартное значение в конкретном промпте без правки конфига |
| B. `#[...]` (предложение Автора) | коротко, знакомый `#` | конфликт с атрибутами Rust (`#[derive]`, `#![...]`) — терять Rust-код нельзя |
| C. `{{...}}` / `#{...}` | знакомые скобки/интерполяция | массовые конфликты с Go/Handlebars/Jinja-шаблонами и Ruby/Sass/Elixir |
| D. `#hide[...]` с `prefix: "#hide["`, `close: "]"`, `escape: "\\"`, стили `placeholder`/`surrogate`, конфиг CLI/TUI/файл (выбран) | 0 конфликтов в корпусах Go/Python/C/docs; самодокументируемо; escape передаёт маркер буквально; Rust/JSON/шаблоны не затрагиваются; default-on и отключаемо | это расширение `we`, не отраслевой стандарт; нужно документировать в IDEA/SPEC/FEATURES/FAQ/руководстве |

## 3. Решение

3.1. **Источник функции:** default-on авто-маскирование + явные inline
маркеры `#hide[...]` (настраиваемые), офлайн pure-Go ядро
`internal/redact`, local vault в памяти, обратное восстановление в
ответе/перед tool calls, сессии/логи/аудит — маскированы.

3.2. **Типы сущностей:** `SECRET`/`PRIVATE_KEY`/`PASSWORD`/`LOGIN`
(ключи, JWT, Bearer/Basic, PEM, присваивания паролей/токенов/логинов),
`EMAIL`, `URL`, `DOMAIN` (с исключением имён файлов), `PHONE`
(RU/международные), `PATH` (Unix/`~`/Windows/UNC), `FIO` (RU),
`ADDRESS` (RU), `GEO` (координаты с проверкой диапазонов), `PASSPORT`
(РФ), `SNILS` (контрольное число), `INN` (10/12 checksum), `CARD`
(Luhn 13–19), `BANK` (IBAN mod97, БИК, 20-значный счёт), `USER`
(`@handle`); `entities`/`allowlist`/`tags` сохраняются.

3.3. **Подстановки:** default `redaction.style: placeholder` — opaque
обратимые токены `__WE_<nonce>_<TYPE>_<n>__` (совместимо с
Presidio/LLM Guard и текущими сессиями); опция `surrogate` —
формат-сохраняющие обратимые суррогаты (`+0 (000) 000-00-01`,
`redacted-1@redacted.invalid`, `/redacted-1/path`, `/...` и т.п.) с
проверкой коллизий; vault только в памяти; оба режима поддерживают
streaming-декодер и идемпотентный `Mask`.

3.4. **Маркеры и escaping:** default
`redaction.markers.enabled: true`, `prefix: "#hide["` (включает
открывающую скобку), `close: "]"`, `escape: "\\"`. `#hide[любой
текст]` принудительно маскирует значение (обходит allowlist/entities,
но не `redaction.enabled: false`); `\#hide[...]` передаёт буквальный
`#hide[...]` без разбора маркера (в LLM/итог без обратного слэша), при
этом авто-детекторы продолжают работать; `\\` — литеральный `\`,
`\]` — литеральная `]` внутри значения; незакрытая конструкция
остаётся литералом; `Mask` идемпотентен (экранированный литерал в
истории не переинтерпретируется).

3.5. **Настройка:** файл (`redaction.markers.{enabled,prefix,close,escape}`,
`redaction.style`), CLI (`we config get/set/unset redaction.markers.*`,
`we redaction markers [show|on|off|prefix X|close X|escape X]`,
`we redaction style [placeholder|surrogate]`), TUI (`/redaction markers
...`, `/redaction style ...`); валидация fail-closed: непустые,
различные, не содержащие друг друга prefix/close/escape; `#[...]`
доступно через `prefix: "#["` с предупреждением о конфликте с Rust.

3.6. **Отключение:** `we redaction off`, `/redaction off`,
`we config set redaction.enabled false` (или YAML
`redaction.enabled: false`) с предупреждением и аудитом; маркеры
отдельно `redaction.markers.enabled: false`.

## 4. Последствия

- Код: `internal/redact` (детекторы/checksum/Luhn/IBAN, маркеры+escape,
  placeholder/surrogate, streaming-декодер, идемпотентность),
  `internal/config` (`RedactionMarkersConfig`, `redaction.style`,
  валидация/эффективные значения, неизвестные ключи), `internal/core`
  (`Mask` для хранения / `MaskForProvider` для исходящего запроса),
  `internal/cmd` (`we redaction markers/style`, `we config`),
  `internal/tui` (`/redaction markers/style`, `/settings`/live reload).
- SPEC: `REQ-SEC-044..047`, `AC-SEC-03`, `SPEC-B/C/D/F/H/Q`.
- Документация: `IDEA.md` `I-20`, `FEATURES.md`, `FAQ.md` (раздел
  «как маскировать чувствительную информацию»), `doc/manual/manual.ru/en`,
  `doc/man/we.ru.1`/`we.1`, research 0008, план 0005, протокол
  `doc/ai/qa/0014.sensitive-data.md`.
- Безопасность: vault не покидает процесс; экранирование не отключает
  авто-детекторы; маркеры не ломают Rust/JSON/шаблоны.

## 4a. Архитектурные представления

- Логическое: `Raw prompt/history/tool output` → `Mask` (маркеры+escape+
  детекторы → vault) → `MaskForProvider` (декодирование escape) →
  провайдер → `StreamDecoder`/`Unmask` → пользователь/tool args.
- Процессное: CLI/TUI/config → `config.RedactionConfig` →
  `redact.Options` (markers/style/entities/allowlist/tags) → engine;
  сессии хранят masked-форму (`Mask`), outbound-копия — provider-форму.
- Данные: `redaction.markers.{enabled,prefix,close,escape}`, `style`,
  `enabled/entities/allowlist/tags` в `config.yaml`/JSON; vault только
  RAM; токены/суррогаты стабильны в сессии.
- Развёртывание: без новых зависимостей/рантаймов; default values
  работают zero-config; отключение явное.

## 5. Риск и пересмотр

Риск ложных срабатываний/пропусков — allowlist/entities/preview/
отключение, checksum/Luhn/mod97, тесты негативов; риск коллизии
суррогатов — проверка по vault/тексту, default placeholder; риск
конфликта пользовательских маркеров — валидация + предупреждение для
`#[`. Пересмотр — при появлении отраслевого стандарта inline-маркеров
или внешних DLP-детекторов через API расширений.

## 6. Ссылки

`doc/ai/research/0008.sensitive-data-masking-practice.md`,
`doc/ai/research/0004.sensitive-data-masking.md`,
`doc/ai/adr/0010-sensitive-data-masking.md`,
`doc/ai/plans/0005.plan-sensitive-data-masking.md`,
`doc/SPEC/SPEC-F-security.md` §2.3, `doc/SPEC/SPEC-Q-acceptance.md`
(`AC-SEC-03`), `doc/ai/quality/DECISIONS.md` (`D-25`, `D-71`).
