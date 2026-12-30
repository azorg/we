# ADR-0094: Capability установленного расширения не зависит от trust workspace

| Поле | Значение |
|---|---|
| Дата | 2026-12-30 |
| Статус | ПРИНЯТО Автором (`D-309`) |
| Решение | `D-309` |
| Область | `internal/cmd`, `doc/SPEC/SPEC-D-interfaces.md`, `doc/SPEC/SPEC-F-security.md`, `extensions/voice`, `doc/manual`, `doc/handbook` |
| Связь | [ADR-0093](0093-zeroconfig-extension-grants-workspace-read.md), [QA-0122](../qa/0122.voice-zero-config-workspace-read.md), [QA-0123](../qa/0123.installed-capability-trust-boundary.md) |

## Контекст

`D-308` и `ADR-0093` ввели автоматическую выдачу объявленных capability для
уникальной установки `~/.we/ext/<name>`, но сохранили проверку доверия
workspace: `deny` в `trust.yaml` или `default-project-trust: denied` блокировали
`session-tasks`, `session-timers`, `editor-*` и `recovery-proposal`. Из-за этого
установленное голосовое расширение не работало в домашнем каталоге или другом
недоверенном workspace, хотя доверие каталога предназначено для проектных
ресурсов (`.we/`, `AGENTS.md`, `.we/ext`, проектные настройки), а не для
установленного пользовательского расширения.

## Решение

1. **Trust относится только к проектным ресурсам.** `REQ-SEC-021` по-прежнему
   требует trust для загрузки проектных `.we/`-ресурсов, включая проектные
   расширения `.we/ext`. Установленное пользовательское расширение
   `~/.we/ext/<name>` получает объявленные capability независимо от trust
   workspace.
2. **Capability установленного расширения.** `capabilityGrant` проверяет
   точку установки, включённость, неизменность манифеста/entry, managed policy
   и явные правила `deny`/`ask`; отсутствие запрета даёт стабильный
   auto-grant ID. Проверка trust workspace удалена из grant и из области
   таймеров/recovery (`setTimerSession` передаёт допустимую область, не
   зависящую от trust).
3. **Границы сохраняются.** Проектные расширения `.we/ext` не загружаются без
   trust; явный `deny`/`ask` в `permissions.yaml`, managed policy, отключение
   расширения и дубликат имени по-прежнему блокируют capability. `/say-read`
   остаётся per-workspace состоянием (`D-308`).

## Последствия и проверки

- Установленное `voice` работает в домашнем каталоге и любом другом
  workspace без `we trust allow` и без ручных `we permissions allow`; для
  голосового вывода в конкретном workspace по-прежнему нужен `/say-read on`.
- Регресс `TestZeroConfigInstalledCapabilityGrant` фиксирует, что `trust.Denied`
  не блокирует auto-grant, а permissions `deny` блокирует и его снятие
  восстанавливает выдачу; `TestProductionTimersGrantAndCutover` проверяет
  таймер после `trust.Denied`.
- Проектные ресурсы и проектные расширения по-прежнему требуют trust
  (`TestRegisterExtensionToolsAndState`, `TestTrustResources`).

| Факт | Источник (URL или файл:строка) | Дата сверки | Уверенность |
|---|---|---|---|
| Текущий grant установленного расширения проверял `trust.Get` и блокировал capability при `Denied` | `internal/cmd/ext_timer_host.go` (до правки `capabilityAllowed`, `capabilityGrant`) | 2026-12-30 | высокая |
| Проектные `.we/`-ресурсы загружаются только после trust | `doc/SPEC/SPEC-F-security.md` (`REQ-SEC-021`), `internal/cmd/trust_resources_test.go` | 2026-12-30 | высокая |
| Установленный voice использует `session-tasks`, `session-timers`, `editor-write` и `request-append` | `extensions/voice/manifest.yaml`, `extensions/voice/main.lua` | 2026-12-30 | высокая |
| `/say-read` хранится per-workspace в `~/.we/ext-state/voice.json` | `doc/SPEC/SPEC-Y-text-speech.md` §2.1, `internal/cmd/voice.go` | 2026-12-30 | высокая |

Пересмотр при изменении модели trust, прав расширений или после инцидента,
не позднее 2027-03-30.
