# ADR-0011: Мультимодальные image content blocks и вложения `@path`

| Поле | Значение |
|---|---|
| Номер | ADR-0011 |
| Файл | `doc/ai/adr/0011-multimodal-image-content-blocks.md` |
| Дата | 2026-12-20 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО |
| Решение | `D-63` |
| Область | `internal/llm`, `internal/core`, `internal/cmd`, `internal/tui`, `internal/session`, `pkg/compaction` |
| Заменяет | — |
| Заменён | — |
| Основание | ответ Автора 2026-12-20 (вариант 1); `REQ-TUI-024`, `REQ-LLM-001`, `SPEC-D` §6 |
| Согласовано | Автор |

## 1. Контекст

`REQ-TUI-024` требует, чтобы `@path` в чате TUI прикреплял к
сообщению/контексту модели содержимое текстового файла или изображение.
Ранее `llm.ContentBlock` описывал только text/thinking/tool_use/
tool_result, а `core.Options` и `tui.Executor` передавали только строку
промпта; изображения были недоступны, и `@image.png` возвращал ошибку.
Для паритета с pi/opencode нужны реальные мультимодальные вложения через
все адаптеры провайдеров.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Расширить `llm.ContentBlock` полями `MediaType`/`Data` (base64) + `core.Options.Attachments`/`ModelInput`, конвертировать в каждом адаптере | единый provider-neutral контракт, явная проверка возможностей модели, работает для CLI/TUI/сессий | правки 4 адаптеров и сериализации сессий; лимит размера |
| B. Отложить изображения после 0.0.1 | минимальный дифф | не закрывает `REQ-TUI-024`/`REQ-LLM-001`, `@image.png` остаётся ошибкой |
| C. Отдельный тип `llm.Attachment` | не трогает `ContentBlock` | дублирует представление content blocks и усложняет историю/redaction |

## 3. Решение

Выбран A.

- `llm.ContentBlock` получает `Type:"image"`, `MediaType` (MIME) и
  `Data` (base64); добавлены `llm.MaxImageBytes = 5 MiB`,
  `llm.ImageMediaType(path)` и `llm.ImageBlock(mediaType, data)`.
- `core.Options.Attachments []llm.ContentBlock` и `ModelInput []string`;
  `core.Run` валидирует image-блоки/размер/base64, отклоняет вложения,
  если `ModelInput` задан без `image`, и формирует user-сообщение как
  `[]ContentBlock` (`text` + изображения). Redaction маскирует текст, но
  не трогает base64-данные изображения.
- `tui.Executor` получает `attachments []llm.ContentBlock`;
  `expandAtMentions` возвращает текст + вложения (текстовые файлы
  встраиваются в промпт, изображения становятся image-блоками).
  `we run` (`expandAtInput`) делает то же для CLI `@path`.
- Адаптеры: Anthropic — `image.source` (`base64`/`media_type`/`data`);
  OpenAI — content parts `text` + `image_url` с data URL; Google —
  `inlineData` (`mimeType`/`data`); Ollama — поле `images` с base64.
  Преобразование общее для обычных и streaming-запросов.
- Сессии сохраняют image-блоки в JSONL (scanner до 16 MiB); HTML-экспорт
  и compaction показывают `[image <media>]` вместо base64.

## 4. Последствия

`SPEC.md` `REQ-LLM-013`/`REQ-TUI-024`/`REQ-LLM-001`, `SPEC-D` §6,
`SPEC-T` §2.1.4, `TRACE`; `internal/llm` (4 адаптера + тесты
`image_test.go`), `internal/core` (`attachments_test.go`),
`internal/tui/attachments.go`, `internal/cmd/run_input.go`,
`internal/session/store.go`/`html.go`, `pkg/compaction/compact.go`;
руководства RU/EN.

## 4a. Архитектурные представления

- Логическое: CLI/TUI `@path` → `expandAtInput`/`expandAtMentions` →
  `core.Options.Attachments` → user `[]llm.ContentBlock` → адаптер
  провайдера.
- Процессное: чтение файла → проверка размера/MIME → base64 →
  валидация `ModelInput` в `core.Run` → HTTP-запрос провайдеру.
- Данные: image-блок в истории/JSONL (`media_type`, `data`); текстовые
  `@path` по-прежнему встраиваются в текст промпта.
- Развёртывание: без новых зависимостей и сетевых требований.

## 5. Риск и пересмотр

Риск размера запроса/сессии — лимит 5 MiB на изображение и 16 MiB
scanner; риск несовместимости локальных OpenAI-совместимых серверов с
`image_url` — явная ошибка провайдера, возможность отключить вложения
через `input: [text]`; риск утечки — redaction не маскирует бинарные
данные, но они отправляются только по явному `@path`. Пересмотр — при
появлении нескольких изображений в tool_result или иных модальностей
(audio/pdf).

## 6. Ссылки

`doc/SPEC/SPEC.md` (`REQ-LLM-001`, `REQ-LLM-013`, `REQ-TUI-024`),
`doc/SPEC/SPEC-D-interfaces.md` §6, `doc/SPEC/SPEC-T-tui-pi-parity.md`,
`D-63`, `REQ-CFG-012`.
