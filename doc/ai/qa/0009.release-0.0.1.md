# Релиз 0.0.1 — протокол сборки и поставки (`AC-REL-001`, `REQ-REL-002`)

| Поле | Значение |
|---|---|
| Дата | 2026-12-20 |
| Версия | 0.0.1 (`VERSION.txt`) |
| Ревизия | `develop` (коммит с этим протоколом; см. `git log -1`) |
| Статус | PASS (артефакты в `dist/`, тег `v0.0.1` после проверок) |

## Артефакты

- `bin/we` — Linux amd64, статический (`CGO_ENABLED=0`), ~13 МБ;
- `bin/we-linux-arm64` — Linux arm64 cross-build;
- `bin/we.exe` — Windows amd64 cross-build; `make windows-check` (Wine
  smoke) PASS;
- `dist/we-0.0.1-linux-amd64.tar.gz`, `dist/we-0.0.1-linux-arm64.tar.gz`,
  `dist/we-0.0.1-windows-amd64.tar.gz`, `dist/we-0.0.1-docs.tar.gz`;
- `dist/docs/0.0.1/` — manual RU/EN TXT/ODT/PDF, `MANIFEST.txt`,
  `SHA256SUMS`, man-страницы RU/EN;
- `dist/CHECKSUMS.txt` — SHA-256 всех артефактов `dist/`;
  проверка `CHECKSUMS=dist/CHECKSUMS.txt bash scripts/checksums.sh check dist`
  PASS; при наличии ключа minisign/gpg создаётся detached-подпись;
- `FEATURES.md`/`FEATURES.pdf` с `FEATURES-SHA256`, `IDEA.md`/`IDEA.pdf`.

## Команды

```bash
make check
make test-race
make e2e-matrix-check
make build build-linux-arm64 build-windows windows-check
make docs
CHECKSUMS=dist/CHECKSUMS.txt bash scripts/checksums.sh sign dist
CHECKSUMS=dist/CHECKSUMS.txt bash scripts/checksums.sh check dist
```

## Откат и совместимость

- Откат бинаря — предыдущий `we` или архив `dist/we-0.0.1-*.tar.gz`;
  данные пользователя (`~/.we/`) не удаляются; конфиг/сессии читаются
  обратно совместимо (JSONL/YAML v1).
- Бэкап конфигурации — `we --backup`/`we config migrate --backup`;
  compaction/сессии — архивы и `we snapshot restore`; пакеты — повторная
  установка предыдущего `.we-pack`.
- Тег `v0.0.1` создаётся после полного набора проверок; существующий тег не
  перезаписывается; push — только по указанию Автора (`D-07`).

## Остатки

- Публикация/merge `develop`→`main` и push тега — по решению Автора
  (`D-10`, `D-07`); артефакты `dist/` в git не входят (`.gitignore`).
- Внешний подписной ключ minisign/gpg в среде отсутствует: созданы
  SHA-256 контрольные суммы; подпись добавляется при наличии ключа.
