# Протокол: маскирование чувствительных данных (`REQ-SEC-044..047`, `AC-SEC-03`)

| Поле | Значение |
|---|---|
| Документ | `doc/ai/qa/sensitive-data.md` |
| Дата | 2026-12-20 |
| Основание | требование Автора 2026-12-20, `D-71`, `ADR-0017`, план 0005 этап 2 |
| Область | `we` 0.0.1, ветка `develop` |
| Основа | `doc/ai/research/0008.sensitive-data-masking-practice.md` |

## 1. Что проверено

1.1. `internal/redact`: авто-детекторы PHONE (RU/международные), EMAIL,
URL, DOMAIN, PATH, FIO, ADDRESS, GEO, PASSPORT, SNILS (контрольное
число), INN (checksum), CARD (Luhn), BANK (IBAN mod97/БИК/20-значный
счёт), SECRET/PRIVATE_KEY, PASSWORD, LOGIN, USER; негативы
(невалидные INN/SNILS/Luhn, имена файлов, Rust `#[derive]`, JSON).

1.2. Inline-маркеры: default `#hide[...]` (`prefix: "#hide["`, `close:
"]"`, `escape: "\\"`, `markers.enabled: true`); `#hide[...]`
принудительно маскирует (обходит allowlist/entities); `\#hide[...]`
передаёт буквальный `#hide[...]` без разбора маркера, авто-детекторы
продолжают работать; `\\`/`\]` — литералы внутри/вне маркера;
незакрытая конструкция — литерал; `Mask` идемпотентен.

1.3. Настройка: файл (`redaction.markers.{enabled,prefix,close,escape}`,
`redaction.style`), CLI (`we config get/set/unset`, `we redaction
markers/style`), TUI (`/redaction markers/style`); валидация
конфликтующих значений; `#[...]` через `prefix: "#["` с
предупреждением о Rust; проектные настройки не переопределяют маркеры.

1.4. Граница LLM (`internal/core`): `Mask` для истории/сессий,
`MaskForProvider` для исходящего запроса; `#hide[login]` не утекает в
provider JSON, `\#hide[literal]` приходит literal; финальный текст
восстановлен; streaming-декодер работает для opaque и surrogate.

1.5. Регресс точности DOMAIN (bug 0017, коммит `3d0d947`):
`current.append(ch)`, `result.append(x)`, `self.foo.bar()`,
`os.path.join(a, b)`, `s.theme`, `s.menu`, `h.mu.Lock()` и др. не
маскируются; `sub.example.com`, `example.ru`, `example.dev`,
`github.com`, email/URL маскируются; `core` сохраняет код в истории
tool result (`Test_DomainDetectorSkipsCodeIdentifiers`,
`Test_DomainDetectorStillMasksRealDomains`,
`TestRun_RedactionKeepsCodeIdentifiersInToolHistory`). Методика
сравнения трёх агентов сохранена в `scripts/bench-agents-humaneval.py`.

1.6. Документация: `IDEA.md` (`I-20`), `SPEC-F/C/D/Q`, `FEATURES.md`,
`FAQ.md` (раздел «как замаскировать чувствительную информацию»),
руководство RU/EN, man, `ADR-0017`, `D-71`.

## 2. Доказательства

```bash
go test ./internal/redact ./internal/core ./internal/config ./internal/cmd ./internal/tui
# ok all

make glossary-check
# glossary-check self-test: ok
# glossary-check: PASS

make check
# check: PASS (we 0.0.1+...)
```

## 3. Остаток

- Шифрованный персистентный vault для resume и внешние DLP-детекторы через
  API расширений — вне объёма этапа 2 (OPEN/далее).
