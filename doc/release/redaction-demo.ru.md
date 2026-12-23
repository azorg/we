# Отчёт о redaction по умолчанию: шаблоны и подстановки

Документ сгенерирован тестом `Test_RedactionDemoReport` пакета `pkg/redact` из фактического вывода `redact.NewDefault()`. Версия {{VERSION}}, дата {{DATE}}, сборка {{BUILD}}.

## 1. Настройки по умолчанию

`redact.NewDefault()` создаёт включённый движок маскирования с формат-сохраняющим стилем `surrogate` и политикой `ask`. Используется встроенная zero-config библиотека шаблонов `we-embedded` без встроенных словарей; vault хранится только в памяти процесса, `Unmask` восстанавливает значения точно. Подстановка сохраняет форму и категорию значения, использует зарезервированные зоны (`.invalid` для email/доменов, документационные диапазоны IP для адресов, `redacted-<n>-<hex>` для путей) и сохраняет контрольные суммы там, где они предусмотрены.

| Параметр | Значение по умолчанию |
|---|---|
| `Enabled` | `true` |
| `Style` | `surrogate` — обратимая формат-сохраняющая подмена; `placeholder` — аварийный fallback |
| `Policy` | `ask` — в `we` решение mask/send принимает пользователь; библиотека хранит значение политики |
| `Libraries` | встроенная `we-embedded` (zero-config) |
| `Dictionaries` | встроенных нет; подключаются только пользовательские словари |
| `Vault` | только в памяти процесса; одно значение даёт одну и ту же подстановку в пределах сессии |

## 2. Состояние встроенной библиотеки шаблонов

Встроенная zero-config библиотека `we-embedded`, версия формата `1`. Шаблонов: 82; видов: 42; встроенных словарей: 0; отключённых шаблонов: 0.

SHA-256 исходного `embedded.yaml`: `0a8ff41688567cd5ccf31e19b1053bde08b47bebd789e6d32520475d784674fd`.

| Вид | Шаблоны | Количество |
|---|---|---|
| `ABA` | us-aba | 1 |
| `ADDRESS` | address-eu, address-intl, address-ru-city, address-ru-region, address-ru-street, address-uk | 6 |
| `BANK` | account-ru, account-ru-bare, bik-ru, iban, kpp-ru, ogrn-ru, ogrnip-ru, swift-bic | 8 |
| `BIRTH_CERT` | birth-cert | 1 |
| `CARD` | card | 1 |
| `CN_ID` | cn-id | 1 |
| `DOMAIN` | domain | 1 |
| `DRIVER_LICENSE` | driver-ru | 1 |
| `EIN` | us-ein | 1 |
| `EMAIL` | email | 1 |
| `FIO` | fio | 1 |
| `GEO` | geo-decimal, geo-dms | 2 |
| `IMEI` | imei-context | 1 |
| `INN` | inn-bare, inn-context | 2 |
| `IP` | ipv4, ipv6 | 2 |
| `ITIN` | us-itin | 1 |
| `JP_CORP_NUMBER` | jp-corp-number | 1 |
| `JP_MY_NUMBER` | jp-my-number | 1 |
| `LOGIN` | login-assignment | 1 |
| `MAC` | mac | 1 |
| `MARRIAGE_CERT` | marriage-cert | 1 |
| `MEID` | meid-context | 1 |
| `OMS` | oms-ru | 1 |
| `PASSPORT` | passport-intl, passport-rf-context, passport-rf-number | 3 |
| `PASSWORD` | password-assignment | 1 |
| `PATH` | path-backslash, path-home, path-unc, path-unix, path-windows | 5 |
| `PHONE` | cn-phone, phone-intl, phone-jp, phone-nanp, phone-ru | 5 |
| `PKI` | pki-dn, pki-fingerprint, pki-san, pki-serial | 4 |
| `POSTAL` | postal-ca, postal-de, postal-ru-index, postal-uk, postal-us, postal-us-state | 6 |
| `PRIVATE_KEY` | private-key | 1 |
| `SECRET` | secret-api-key, secret-assignment, secret-basic, secret-bearer, secret-jwt | 5 |
| `SERIAL` | serial-context | 1 |
| `SNILS` | snils, snils-context | 2 |
| `SSH_KEY` | ssh-key-fields, ssh-public-key | 2 |
| `SSH_TARGET` | ssh-target | 1 |
| `SSN` | us-ssn | 1 |
| `URL` | url-sensitive | 1 |
| `USCC` | cn-uscc | 1 |
| `USER` | user | 1 |
| `UUID` | uuid | 1 |
| `VEHICLE_DOC` | vehicle-doc-ru | 1 |
| `VIN` | vin-bare, vin-context | 2 |

## 3. Демонстрация подстановок по умолчанию

Для воспроизводимости отчёта генератор фиксирует зерно (nonce) движка; рабочий движок выбирает случайное зерно на сессию. Таблица показывает точный вход, распознанный вид сущности, surrogate, полученный движком по умолчанию, и что именно сохранено. Переводы строк в многострочных примерах показаны как `\n`.

### 3.1. Документы, реквизиты и банковские данные

| Вид | Вход | Surrogate | Что сохранено |
|---|---|---|---|
| `PASSPORT` | `паспорт 45 06 123456` | `паспорт 58 95 060122` | слово «паспорт», разделители, длины серии и номера |
| `SNILS` | `СНИЛС 112-233-445 95` | `СНИЛС 739-709-899 77` | формат `NNN-NNN-NNN NN` и валидная контрольная сумма |
| `BIRTH_CERT` | `свидетельство о рождении I-АК № 001247` | `свидетельство о рождении W-ЭБ № 695985` | префикс и формат бланка `X-XX № NNNNNN` |
| `MARRIAGE_CERT` | `свидетельство о браке II-МЮ № 123456` | `свидетельство о браке GJ-АП № 651389` | префикс и формат бланка `X-XХ № NNNNNN` |
| `INN` | `ИНН 7707083890` | `ИНН 4486502962` | 10 цифр и валидная контрольная сумма ИНН |
| `BANK` | `БИК 044525225, расчетный счет 40702810100000000001` | `БИК 048777225, расчетный счет 40702810814846720999` | валидный БИК (последние 3 цифры сохранены), счёт валиден по контрольному ключу для нового и исходного БИК |
| `BANK` | `ОГРН 1027700132195` | `ОГРН 3802383243440` | 13 цифр и валидная контрольная сумма ОГРН |
| `BANK` | `ОГРНИП 304500116000157` | `ОГРНИП 445395938135742` | 15 цифр и валидная контрольная сумма ОГРНИП |
| `BANK` | `КПП 770701001` | `КПП 986166126` | 9 цифр и префикс `КПП` |
| `BANK` | `IBAN DE89370400440532013000` | `IBAN DE14171137115385016069` | код страны, длина и контрольная сумма mod-97 |
| `CARD` | `карта 4111 1111 1111 1111` | `карта 4738 9587 5199 1613` | разбиение по 4 цифры и контрольная сумма Луна |
| `POSTAL` | `почтовый индекс 101000` | `почтовый индекс 836329` | словосочетание и 6 цифр индекса |

### 3.2. Контакты, сеть и координаты

| Вид | Вход | Surrogate | Что сохранено |
|---|---|---|---|
| `PHONE` | `телефон +7 (926) 123-45-67` | `телефон +7 (494) 934-31-48` | формат `+7 (NNN) NNN-NN-NN` и число цифр |
| `EMAIL` | `email alice@example.com` | `email fqjzq@qgnzkah.invalid` | форма `user@domain` в зарезервированной зоне `.invalid` |
| `URL` | `сайт https://user:secret@example.com:8443/v1/users/42?token=abc123&page=2#frag` | `сайт https://lwwq:iniubb@yinslua.invalid:8443/l9/toqny/55?token=rfd635&page=3#edvv` | схема, порт, сегменты пути, имена query-параметров и fragment; значения заменены |
| `GEO` | `координаты 55.7558, 37.6173` | `координаты 86.3658, 121.9765` | десятичный формат, число знаков после запятой, диапазоны широты/долготы |
| `IP` | `IP 192.0.2.10` | `IP 203.0.113.233` | IPv4 из документационных диапазонов (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`) |
| `MAC` | `MAC 00:1A:2B:3C:4D:5E` | `MAC 0A:08:1B:B3:2D:9A` | 6 байт в верхнем регистре; первый байт — локально администрируемый |
| `UUID` | `UUID 550e8400-e29b-41d4-a716-446655440000` | `UUID a8446eb2-f446-4ff1-a2b0-dee51e3166a2` | UUID той же версии (v4), нижний регистр, тот же размер |

### 3.3. Секреты и учётные данные

| Вид | Вход | Surrogate | Что сохранено |
|---|---|---|---|
| `SECRET` | `API-ключ: sk-ant-abcdefghijklmnop1234567890` | `API-ключ: sk-ant-ttmgoqfleheysoqz0851496221` | префикс `sk-ant-`, длина и алфавит секрета |
| `SECRET` | `JWT: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c` | `JWT: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.qzTarOYqVqTpPaK5JLR0SHjrZkkksjKmEWU5ZlcriL6cVP5cRw3.IvvZwnKAYTuWTO5GG7slcLbUe63WPw5jIX_neWpzo2p` | три base64url-сегмента той же длины; заголовок сохранён, payload и подпись заменены |
| `SECRET` | `Authorization: Bearer abcdefghijklmnop1234567890` | `Authorization: Bearer wukzvgylgwarvhpm2952813484` | схема `Bearer`, длина и алфавит токена |
| `LOGIN` | `login: alice_login` | `login: wtvdx_jmpvs` | человекоподобная форма логина той же длины |
| `PASSWORD` | `password: my-secret-pass` | `password: xl-brjeub-lvcl` | длина, классы символов и разделители пароля |

### 3.4. Персональные данные и файлы

| Вид | Вход | Surrogate | Что сохранено |
|---|---|---|---|
| `FIO` | `ФИО: Иванов Иван Иванович` | `ФИО: Ясшгвч Эеыл Пяэаыгдж` | три слова, кириллица, регистр и длины слов |
| `ADDRESS` | `адрес: г. Москва, ул. Тверская, д. 1, кв. 2` | `адрес: г. Ряфощк, ул. Гннгюжюп, д. 4, кв. 3` | структура `г.`, `ул.`, `д.`, `кв.` и разделители |
| `PATH` | `файл: /home/alice/project/internal/main.go` | `файл: /redacted-1-4699/redacted-2-6c7d/redacted-3-b50d/redacted-4-465e/redacted-5-df7e.go` | абсолютный путь, число сегментов, расширение `.go`, маркеры `redacted-<n>-<hex>` |
| `USER` | `контакт: @alice_handle` | `контакт: @jqceh_eibuxw` | префикс `@` и форма никнейма |

### 3.5. Сводный пример

Исходный текст:

```text
Запрос клиента: Иванов Иван Иванович, паспорт 45 06 123456, СНИЛС 112-233-445 95.
Свидетельство о рождении I-АК № 001247, свидетельство о браке II-МЮ № 123456.
Телефон +7 (926) 123-45-67, почта alice@example.com, почтовый индекс 101000.
Адрес: г. Москва, ул. Тверская, д. 1, кв. 2; координаты 55.7558, 37.6173.
Сайт https://user:secret@example.com/v1?token=abc123, ключ sk-ant-abcdefghijklmnop1234567890.
Authorization: Bearer abcdefghijklmnop1234567890; JWT: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c
login: alice_login, password: my-secret-pass; файл /home/alice/project/internal/main.go.
```

После redaction по умолчанию:

```text
Запрос клиента: Ясшгвч Эеыл Пяэаыгдж, паспорт 58 95 060122, СНИЛС 739-709-899 77.
Свидетельство о рождении W-ЭБ № 695985, свидетельство о браке GJ-АП № 651389.
Телефон +7 (494) 934-31-48, почта fqjzq@qgnzkah.invalid, почтовый индекс 836329.
Адрес: г. Ряфощк, ул. Гннгюжюп, д. 4, кв. 3; координаты 86.3658, 121.9765.
Сайт https://ggpj:nkxoyw@twwwwfr.invalid/m7?token=nxm964, ключ sk-ant-ttmgoqfleheysoqz0851496221.
Authorization: Bearer jmqtkpkaoeljtfiq3653850186; JWT: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.icFmcKYbMpRmPnV7SGK0NIwoSuhvkkBrLTZ7HhwnuR9xZW2dSt9.OeyMzaGCHPlQCP1HR0mmwLrXg47WEp1xEO_uuYyro1h
login: wtvdx_jmpvs, password: xl-brjeub-lvcl; файл /redacted-1-99d2/redacted-2-5227/redacted-3-3949/redacted-4-5678/redacted-5-fa68
```

Распознанные виды сущностей (по алфавиту): `ADDRESS`, `BIRTH_CERT`, `EMAIL`, `FIO`, `GEO`, `LOGIN`, `MARRIAGE_CERT`, `PASSPORT`, `PASSWORD`, `PATH`, `PHONE`, `POSTAL`, `SECRET`, `SNILS`, `URL`.

Тест проверяет, что в маскированном тексте не осталось исходных значений, что каждая подстановка обратима и что распознаны ожидаемые виды сущностей.

### 3.6. Ручное маскирование inline-маркерами

Значение, обёрнутое во встроенный inline-маркер маскирования, маскируется даже если автоматический детектор его не распознал; сам маркер заменяется вместе со значением, а окружающий текст сохраняется.

Исходный текст:

```text
кодовое имя: #hide[project-codename]
```

После маскирования:

```text
кодовое имя: gocnloy-rdxkafel
```

Префикс, закрывающая последовательность и escape настраиваются (`redaction.markers.*`); экранирование передаёт маркер буквально без отключения автоматических детекторов.

Обратный маркер #as-is[...] отключает redaction для заключённого вхождения: литеральное содержимое уходит в LLM без ограничителей маркера, а авто-детекторы, теги и inline-маркеры внутри него не применяются.

Исходный текст:

```text
кодовое имя: #as-is[alice@example.com]
```

В запросе к LLM:

```text
кодовое имя: alice@example.com
```

Экранирование `\#as-is[...]` передаёт конструкцию буквально с работающими авто-детекторами; `]` и `\` — литеральные внутри значения. Не используйте маркер для недоверенного текста.

## 4. Проверка и воспроизведение

Отчёт формируется тестом `Test_RedactionDemoReport` пакета `pkg/redact` из реального вывода движка по умолчанию. Для каждой строки тест проверяет распознанный вид, отсутствие исходного значения, сохранение формы/контрольных сумм и обратимость (`Unmask(Mask(x)) == x`), затем сверяет сгенерированный Markdown с обоими файлами отчёта (RU и EN) и проверяет SHA-256 встроенной библиотеки. Реальные персональные данные не используются.

После изменения шаблонов или правил подстановки отчёт перегенерируется тестом, а PDF собирается командой `make docs`:

```bash
go test ./pkg/redact -run Test_RedactionDemoReport -count=1
WE_UPDATE_REDACTION_DEMO=1 go test ./pkg/redact -run Test_RedactionDemoReport -count=1
make docs
```

Готовые PDF: `dist/docs/{{VERSION}}/redaction-demo.pdf` и `dist/docs/{{VERSION}}/redaction-demo.en.pdf`.
