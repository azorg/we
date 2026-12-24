---
id: config
title: Конфигурация и zero-config
summary: Файлы настроек, приоритеты, команды управления и мастер
tags: [конфигурация, настройки, zero-config, config.yaml, мастер]
---

# Конфигурация и zero-config

## Файлы и принципы

- Файлы состояния в `~/.we/`: `config.yaml`, `models.yaml`, `auth.yaml`,
  `permissions.yaml`, `mcp.yaml`, `trust.yaml`, `keybindings.yaml`,
  `redaction.yaml`. YAML — основной формат, JSON — запасной.
- Проектные файлы в `.we/` загружаются только после доверия проекту.
- Zero-config: пустой каталог `~/.we` валиден; без модели CLI подсказывает
  мастер, TUI показывает `not configured` в футере.
- Приоритет: опции командной строки > переменные окружения > файлы
  конфигурации > значения по умолчанию.
- Запись атомарная, символьные ссылки и права проверяются; комментарии
  сохраняются (yconf); блокировка — `<dir>/lock/<файл>.lock`.

## Управление из CLI и TUI

- Каждый файл — отдельная команда: `we config|models|keys|mcp|permissions|trust|auth|redaction`
  и те же команды в TUI с ведущей косой чертой.
- Формы: `<команда>` без аргументов на TTY открывает дерево файла;
  `<команда> <путь>` — чтение; `<команда> <путь> <значение>` — запись;
  `<команда> unset <путь>` — сброс; `<команда> <операция>` — операция.
- Путь листа — без префикса команды: `we config ui.lang ru`,
  `we config http-proxy http://host:3128`, `/config theme dark`.
- `TAB`/стрелки — допустимые значения и пути; `Esc` отменяет шаг без записи;
  секретные листья скрыты.
- `we config show`, `we config validate`, `we config reload` — просмотр,
  проверка и перезагрузка; `we config path`, `init`, `migrate`, `edit`,
  `reset` — файловые операции.
- Часть изменений применяется на лету; требующие перезапуска помечены в
  `/config`.

## Мастер и first run

- В TUI `/models` запускает мастер провайдера/модели/ключа (ключ вводится
  скрыто).
- В CLI: `we models provider add ...`, `we models model add ...`, ключ
  `echo "$KEY" | we auth set --provider <имя> --api-key-stdin`, затем
  `we models default-model <провайдер>/<модель>`.
- Проверка: `we doctor` (конфигурация, провайдеры, права, пути).

## Основные секции `config.yaml`

- `ui` (язык, тема, футер, локальные настройки), `output`, `markdown`,
  `redaction`, `permission-mode`, `http-proxy`, `limits`, `sessions`,
  `extensions`, `paths`, `images`, `retry`, `timeout`.
- Полный перечень путей с описанием — тема `reference-config`.
- Секреты в файлах состояния не хранятся открыто: ключи — в `auth.yaml`
  (режим 0600) или переменные окружения провайдеров.
