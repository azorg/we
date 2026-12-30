# ADR-0093: Zero-config права установленных расширений и per-workspace `/say-read`

| Поле | Значение |
|---|---|
| Дата | 2026-12-30 |
| Статус | ПРИНЯТО Автором (вариант A, `D-308`) |
| Решение | `D-308` |
| Область | `internal/cmd`, `extensions/voice`, `doc/SPEC/SPEC-D-interfaces.md`, `doc/SPEC/SPEC-Y-text-speech.md` |
| Связь | [ADR-0091](0091-voice-extension-local-helper.md), [QA-0122](../qa/0122.voice-zero-config-workspace-read.md) |

## Контекст

`voice` установлен один раз в `~/.we/ext/voice`, но его capability-гранты
(`session-tasks`, `session-timers`, `editor-write`, `editor-submit`) требовали
явных project-scoped правил в каждом workspace. После удаления
`permissions.yaml`/`trust.yaml` `Alt+V` возвращал `permission_denied`, что
противоречит zero-config (`REQ-ZERO-001`, `D-18`). Кроме того, режим
`/say-read` хранился глобально в `~/.we/ext-config/voice.yaml`, поэтому
несколько экземпляров `we` в разных workspace не могли независимо выбирать,
кто проговаривает ответы.

## Решение

1. **Права установленного расширения.** Для уникальной пользовательской
   установки `~/.we/ext/<name>` объявленные в манифесте boolean-capabilities
   выдаются автоматически (автоматический стабильный grant ID). Явные
   `deny`/`ask` в `permissions.yaml`, managed policy, отключение расширения,
   `deny` доверия workspace и дубликат имени блокируют capability; явный
   `allow` возвращает ID правила. Работа с `we.storage`/`we.settings`
   остаётся ограничена манифестом и точкой установки.
2. **Глобальные настройки voice.** Язык, модель, Piper, голос, проигрыватель,
   сокращения и прочее остаются в `~/.we/ext-config/voice.yaml`.
3. **Per-workspace `/say-read`.** `read-enabled:<canonical-workdir>` и
   `read-once:<canonical-workdir>` хранятся в `~/.we/ext-state/voice.json`.
   `once` потребляется атомарным `delete` под межпроцессной блокировкой;
   пустой файл удаляется. TUI и CLI работают с одним форматом ключей.
4. **Хранилище расширений.** `internal/cmd/ext_storage.go` читает актуальный
   файл без внутрипроцессного кэша и пишет под
   `~/.we/lock/ext-state-<name>.lock` через `yconf.WithLock`, поэтому отдельные
   процессы `we` наблюдают записи и удаления друг друга.

## Последствия и проверки

- Ручные `we permissions allow` для `session-tasks`, `session-timers`,
  `editor-*`, `recovery-proposal` больше не нужны; отзыв auto-grant выполняется
  явным `deny`, а не `revoke` (revoke удаляет только allow-правило).
- Проектные расширения `.we/ext` не получают auto-grant (требуется
  пользовательская установка и доверие проекта для загрузки проектных ресурсов).
- Проверки: `TestZeroConfigInstalledCapabilityGrant`,
  `TestProductionLuaTasks`, `TestProductionTimersGrantAndCutover`,
  `TestSayReadPerWorkspaceStorage`, `Test_Read_PerWorkspaceAndSingleConsumer`,
  `go run ./tools/luatest extensions/voice`; живой TUI в `/home/user/work/xlog`
  без voice-правил в `permissions.yaml` — `Alt+V` -> `VOICE starting`.

Пересмотр при изменении модели прав/хранилища расширений или после инцидента,
не позднее 2027-03-30.
