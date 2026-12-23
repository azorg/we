# Руководство по эксплуатации / Operating manual

- Русский: [`manual.ru.md`](manual.ru.md)
- English: [`manual.en.md`](manual.en.md)
- Руководство пользователя по Lua/MCP (RU): [`extension-user-guide.ru.md`](extension-user-guide.ru.md)
- Lua/MCP user guide (EN): [`extension-user-guide.en.md`](extension-user-guide.en.md)
- Руководство автора расширений (RU): [`extensions.ru.md`](extensions.ru.md)
- Extension author's guide (EN): [`extensions.en.md`](extensions.en.md)

`make docs` собирает пользовательские `extension-user-guide.pdf` и
`extension-user-guide.en.pdf` в `dist/docs/<версия>/`.

Обе версии — артефакты (`REQ-DOC-001`); при изменении поведения CLI/TUI/
конфигурации обновляются синхронно. Руководство автора расширений —
отдельный документ (`REQ-DOC-012`): по `make docs` собираются
`extensions.pdf` и `extensions.en.pdf` рядом с `manual.pdf` и
`manual.en.pdf` в `dist/docs/<версия>/`.
