---
name: voice
description: Local Linux voice extension setup and troubleshooting (RU/EN)
disable-model-invocation: true
---

# Voice — русский

Локальная диктовка RU/EN в TUI `we`, опциональное чтение размеченных итоговых
ответов, озвучивание текста/файлов и локальная расшифровка аудиофайлов
(`/transcribe`). Первый срез — только Linux; Windows не поддерживается. Проверки без
устройств не подтверждают работу живого микрофона и динамиков.

## Установка

Нужны Python 3.10+, FFmpeg, `whisper-cli` с поддержкой Silero VAD (например,
[whisper.cpp v1.8.2](https://github.com/ggml-org/whisper.cpp/tree/4979e04f5dcaccb36057e059bbaed8a2f5288315)),
проверенные веса Whisper и VAD, eSpeak NG и один локальный проигрыватель.
Для PulseAudio или PipeWire-Pulse выберите `paplay`, для ALSA — `aplay`, для
чистого PipeWire — `pw-play`. Установите `whisper-cli` отдельно и добавьте его
в `PATH`. Для синтеза и озвучивания без распознавания `whisper-cli` и веса не нужны, а для `/transcribe` нужны вместе с FFmpeg. Piper —
необязательная альтернатива: укажите путь к доверенному CLI и локальной модели
`.onnx` с соседним `.onnx.json`. Проверьте лицензии движка, весов и корпусов
отдельно; веса в комплект не входят.

**Пакеты и команды установки** — в [общем блоке ниже](#setup-commands--команды-установки).
Запускайте из корня репозитория. При пакетной установке сначала просмотрите хеш,
подпись и права, потом подтвердите. Держите `we-voice-helper` в доверенном
каталоге `PATH`, не в каталоге проекта. Проверьте SHA-256 загруженных моделей
до запуска; `base` — быстрый профиль, `small` — необязательный более медленный. Piper необязателен и требует явного SHA-256 весов (`piper-sha256`).

**Права.** Ручные правила `we permissions allow` не нужны: для уникальной
пользовательской установки `~/.we/ext/voice` объявленные в манифесте
возможности (`exec: [we-voice-helper]`, `session-tasks`, `session-timers`,
`editor-write`, `editor-submit`, `request-append: [context]`,
`settings-write: true`, `storage: true`, `secrets: [HOME, XDG_RUNTIME_DIR,
PULSE_SERVER]`) действуют автоматически (zero-config) в любом текущем
каталоге агента. Явные правила `deny`/`ask` в `permissions.yaml`, managed
policy или отключение расширения запрещают capability. Доверие workspace
относится только к проектным ресурсам и не блокирует capability
установленного расширения. Не разрешайте произвольный
`exec`, сеть или произвольный доступ к хранилищу. Хранилище используется
только для per-workspace режима `/say-read` (`~/.we/ext-state/voice.json`).

## Использование и диагностика

- Плоские команды без подкоманд: ввод — `/voice`, `/voice-stop`, `/voice-level`, `/voice-lang [auto|ru|en]`, `/voice-model [base|small]`, `/voice-settings`; вывод — `/say`, `/say-test`, `/say-list`, `/say-select`, `/say-read`, `/say-lang [auto|ru|en|mixed]`, `/say-engine`, `/say-player`, `/say-settings`, `/say-stop`; файловый режим — `/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] FILE`; горячие клавиши — `/voice-shortcuts [NAME [KEY]|reset|--defaults]`, `/voice-shortcuts-wizard`. CLI-имена совпадают без `/`: `we voice`, `we voice-stop`, `we voice-lang`, …, `we say`, `we say-test`, `we say-list`, …, `we transcribe`, …. `/voice-lang` задаёт общий сохранённый язык ввода и вывода (по умолчанию `auto` — по письменности); `/say-lang` задаёт отдельный сохранённый язык вывода, где `auto` следует за `/voice-lang`, `ru`/`en` фиксируют голос вывода, а `mixed` включает тандем RU/EN (в том числе при чтении ответов). Флаг `--lang` у `/say` перекрывает оба сохранённых значения только на одну команду. `/voice-settings` показывает параметры и диагностику ввода.
- `/voice` или `Alt+V` — начать или остановить запись. После лимита
  `Alt+V` подтверждает распознавание. По завершении по `Alt+V` готовый
  текст автоматически доставляется: в пустой редактор — сразу отправляется
  в чат (отменить можно `Escape` до отправки), в непустой — вставляется в
  позицию курсора с undo и разделяющими пробелами, не затирая черновик и
  без отправки (отправьте `Enter` после проверки). Команды `/voice`/`/voice-stop`
  редактор не меняют и ничего не отправляют.
  `/voice-stop`, `Alt+X` или `Escape` — отмена записи и воспроизведения.
  `Escape` останавливает только активную голосовую операцию; вне её сохраняет
  штатное действие TUI (очищает черновик или прерывает ход).
- `/say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]` — проговорить заданную
  фразу, текстовый/Markdown-файл (`--file`, `-f`, `-file`, `--f`), последний
  успешный ответ текущего сеанса (без текста) или тестовую фразу. `--lang`
  (`-l`, `-lang`, `--l`) переопределяет сохранённый язык для этой команды:
  `auto` определяет письменность, `ru`/`en` задают один голос, `mixed` включает
  тандем двух голосов RU/EN (английские фрагменты читаются `piper_model_en` или
  голосом eSpeak `en-us` при наличии). Без `--lang` используется сохранённый
  `/say-lang`, а при его значении `auto` — `/voice-lang`. `--out FILE` (`-out`, `--wav`, `-wav`, `-o`) сохраняет звук в
  новый `.wav`/`.mp3`/`.ogg` файл вместо воспроизведения; существующий файл
  отклоняется, права 0600, для mp3/ogg нужен `ffmpeg`. Порции текста
  показываются в транскрипте по мере речи; `Escape` останавливает. В CLI
  используйте `we say` с теми же флагами: порции печатаются на stdout по мере
  проговаривания. Файл — обычный UTF-8 до 64 КиБ; итог речи до 12 КиБ.
- `/say-test [--lang auto|ru|en]` — тестовая фраза; `/say-list` и
  `/say-select [--lang ru|en] NAME` — голоса Piper из `piper_voice_dir`
  (проверяются `.onnx`/`.json` и SHA-256, сохраняются `piper_model`/`piper_sha256` или `_en` и `tts_engine=piper`; для eSpeak — `voice`);
  `/say-read [on|off|once|toggle|status]` и `Alt+R` — озвучивание ответов
  для текущего workspace (хранится в `~/.we/ext-state/voice.json` по
  ключам `read-enabled:<workdir>`/`read-once:<workdir>`; `once` —
  проговорить следующий ответ в этом workspace и удалить маркер, пустой
  файл состояния удаляется; разные экземпляры `we` в разных workspace
  настраиваются независимо);
  `/say-lang`, `/say-engine`, `/say-player`, `/say-settings`, `/say-stop` — вывод.
- `/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE`
  — файловый режим без микрофона: локально расшифровать обычный WAV/FLAC
  (до 128 МиБ) в новый UTF-8-файл (по умолчанию путь входа с заменой
  суффикса на `.txt`); `--out` (`-o`, `-out`) задаёт другую новую цель,
  `--lang` (`-l`, `-lang`, `--l`) и `--model` (`-model`) переопределяют
  сохранённые язык и модель. FFmpeg декодирует в моно PCM 16 кГц 16 бит,
  `whisper-cli` работает с Silero VAD; ход работы показывается, отмена —
  `Escape`/`Alt+X`/`/voice-stop`, в CLI `Ctrl+C`/`Escape` (код 130).
  Существующий файл/симлинк, совпадение входа и выхода и нехватка места
  отклоняются; исходный файл не меняется, частичный файл не публикуется,
  права 0600, ограничение длины записи 1800 с, текста — 4 МиБ. CLI-форма:
  `we transcribe …` (печатает путь результата). Текст — данные документа,
  не команды агенту; редактор и ход модели не затрагиваются.
- `/voice-shortcuts [NAME [KEY]|reset|--defaults]` и `/voice-shortcuts-wizard`
  — просмотр, проверка, сброс и пошаговое изменение горячих клавиш (по
  умолчанию: `alt+v` — диктовка, `alt+x` — отмена, `alt+r` — чтение;
  `Escape` фиксирован; значения также правятся в `~/.we/ext-config/voice.yaml`
  и через `we voice-shortcuts*`; применение — после перезапуска TUI).
- `/voice-level` — проверка уровня без запроса к модели.
  `we-voice-helper --self-test` — автономная проверка без микрофона,
  проигрывателя и весов.
- `we-voice-helper doctor` не открывает аудиоустройства. `ok: true` и список `issues` в JSON означают: Linux, доступны FFmpeg, `whisper-cli` с VAD, eSpeak NG
  и выбранный плеер, проверены SHA-256 выбранной модели (`base` или `small`)
  и Silero VAD; при проблемах возвращается `ok: false` и список `issues` (код выхода 0, чтобы расширение могло показать отчёт). Для других путей укажите
  `--model-path` и `--vad-model`, для другого плеера — `--player`.
  `version: null` для `whisper-cli` допустимо, если CLI не сообщает версию,
  но поддержка VAD обнаружена. При проблемах со звуком отдельно проверьте
  локальный сеанс PulseAudio/PipeWire или ALSA и выбранный маршрут.

Помощник не передаёт аудио по сети, не скачивает веса и не логирует речь.
При ручной отправке текст обрабатывается как обычный запрос `we`: его может
получить настроенная удалённая LLM, со стандартными расходами и правилами
хранения провайдера. Озвучивание не требует второго запроса к LLM.

# Voice — English

Local RU/EN dictation in the `we` TUI, optional playback of marked final
replies, speaking text/files and local audio-file transcription
(`/transcribe`). The first slice is Linux-only; Windows is not supported. Offline
checks do not establish live microphone or speaker acceptance.

## Installation

Install Python 3.10+, FFmpeg, a Silero VAD-capable `whisper-cli` (for example,
[whisper.cpp v1.8.2](https://github.com/ggml-org/whisper.cpp/tree/4979e04f5dcaccb36057e059bbaed8a2f5288315)),
verified Whisper and VAD weights, eSpeak NG, and one local player. Use `paplay`
for PulseAudio or PipeWire-Pulse, `aplay` for ALSA, or `pw-play` for native
PipeWire. Install `whisper-cli` separately and put it on `PATH`. Read-aloud
alone needs neither `whisper-cli` nor its weights; `/transcribe` needs them
together with FFmpeg. Piper is optional: configure a trusted local CLI, an `.onnx` model with its adjacent `.onnx.json`, and its expected SHA-256 digest (`piper-sha256`); use `piper_model_en`/`piper_sha256_en` for an English voice. Check
the engine, model, and dataset licenses separately; no weights are bundled.

See the [shared setup commands below](#setup-commands--команды-установки).
Run installation commands from the repository root. For a pack install, review
the hash, signature status, and permissions before approving. Keep
`we-voice-helper` in a trusted directory on `PATH`, not in your project.
Verify the downloaded SHA-256 hashes before use. `base` is the fast profile;
`small` is an optional slower profile.

**Permissions.** No manual `we permissions allow` rules are required. For a
unique user installation (`~/.we/ext/voice`) the capabilities declared in the
manifest (`exec: [we-voice-helper]`, `session-tasks`, `session-timers`,
`editor-write`, `editor-submit`, `request-append: [context]`,
`settings-write: true`, `storage: true`, `secrets: [HOME, XDG_RUNTIME_DIR,
PULSE_SERVER]`) are granted automatically (zero-config) in any current agent
directory. Explicit `deny`/`ask` rules in `permissions.yaml`, managed policy
or disabling the extension block them. Workspace trust applies only to
project resources and does not gate capabilities of an installed extension. Do not grant arbitrary execution, networking,
or arbitrary storage access. Storage is used only for the per-workspace
`/say-read` mode (`~/.we/ext-state/voice.json`).

## Usage and troubleshooting

- Flat commands without subcommands: input — `/voice`, `/voice-stop`,
  `/voice-level`, `/voice-lang [auto|ru|en]`, `/voice-model [base|small]`,
  `/voice-settings`; output — `/say`, `/say-test`, `/say-list`, `/say-select`,
  `/say-read`, `/say-lang [auto|ru|en|mixed]`, `/say-engine`, `/say-player`,
  `/say-settings`, `/say-stop`; file mode — `/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] FILE`;
  hotkeys — `/voice-shortcuts [NAME [KEY]|reset|--defaults]`,
  `/voice-shortcuts-wizard`.
  CLI names match without `/`: `we voice`, `we voice-stop`, `we voice-lang`, …,
  `we say`, `we say-test`, `we say-list`, …, `we transcribe`, …. `/voice-lang` sets the saved
  language shared by input and output (default `auto`: detect the script);
  `/say-lang` sets the separate saved output language, where `auto` follows
  `/voice-lang`, `ru`/`en` force one output voice, and `mixed` enables the
  RU/EN tandem (including reading answers). A `--lang` flag on `/say` overrides
  both saved values for one command only. `/voice-settings` shows input
  settings and diagnostics.
- `/voice` or `Alt+V` starts or stops recording. At the limit, `Alt+V` confirms
  recognition. When recognition finishes after `Alt+V`, the verified text is
  delivered automatically: an empty editor submits it to the chat immediately
  (`Escape` before submission cancels); a non-empty editor inserts it at the
  cursor with undo and separating spaces without overwriting the draft or
  sending it (review and press `Enter`). `/voice`/`/voice-stop` commands never
  change the editor or send a request. `/voice-stop`, `Alt+X` or `Escape`
  cancels capture and playback. `Escape` stops only active voice work; otherwise
  it keeps its built-in TUI meaning (clears the draft or interrupts the turn).
- `/say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]` speaks explicit
  text, a Markdown/plain-text file (`--file`, `-f`, `-file`, `--f`), the last
  successful answer of the current session when no text is given, or a test
  phrase. `--lang` (`-l`, `-lang`, `--l`) overrides the saved language for this
  command: `auto` detects the script, `ru`/`en` force one voice, `mixed` enables
  the two-voice RU/EN tandem (English fragments use `piper_model_en` or the
  eSpeak `en-us` voice when available). Without `--lang` the saved `/say-lang`
  is used, and when it is `auto` — `/voice-lang`. `--out FILE` (`-out`, `--wav`, `-wav`, `-o`) saves the audio
  to a new `.wav`/`.mp3`/`.ogg` file instead of playing it; an existing target
  is refused, mode 0600 is used, and mp3/ogg require `ffmpeg`. Spoken chunks
  are shown in the transcript as they play; `Escape` stops playback. In the
  CLI, `we say` takes the same flags and prints chunks to stdout progressively.
  Files must be regular UTF-8 files of at most 64 KiB; normalized speech is
  limited to 12 KiB.
- `/say-test [--lang auto|ru|en]` speaks the test phrase; `/say-list` and `/say-select [--lang ru|en] NAME` list or choose an installed Piper voice from
  `piper_voice_dir` (`.onnx`/`.json` and SHA-256 are checked; `piper_model`/
  `piper_sha256` or the `_en` pair and `tts_engine=piper` are saved; eSpeak
  saves `voice`); `/say-read [on|off|once|toggle|status]` and `Alt+R` control spoken
  answers for the current workspace (`~/.we/ext-state/voice.json`, keys
  `read-enabled:<workdir>`/`read-once:<workdir>`); `once` speaks only the next
  answer in that workspace and deletes its marker; an empty state file is
  removed; separate `we` instances in different workspaces are independent;
  `/say-lang`, `/say-engine`, `/say-player`, `/say-settings`, `/say-stop` manage
  output.
- `/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE`
  is the file mode without a microphone: locally transcribe a regular WAV/FLAC
  file (up to 128 MiB) into a new UTF-8 file (default: the input path with the
  suffix replaced by `.txt`); `--out` (`-o`, `-out`) selects another new
  target, `--lang` (`-l`, `-lang`, `--l`) and `--model` (`-model`) override the
  saved language and model. FFmpeg decodes to mono 16 kHz 16-bit PCM and
  `whisper-cli` runs with Silero VAD; progress is shown, cancellation is
  `Escape`/`Alt+X`/`/voice-stop`, in the CLI `Ctrl+C`/`Escape` (exit 130).
  An existing target or symlink, input equal to output, and insufficient free
  space are refused; the source stays unchanged, no partial file is published,
  files are 0600, audio length is limited to 1800 s and text to 4 MiB. CLI
  form: `we transcribe …` (prints the output path). The transcript is document
  data, not commands to the agent; neither the editor nor a model turn is used.
- `/voice-shortcuts [NAME [KEY]|reset|--defaults]` and
  `/voice-shortcuts-wizard` list, validate, reset, or interactively change
  hotkeys (defaults: `alt+v` dictation, `alt+x` cancel, `alt+r` read;
  `Escape` is fixed; values are also editable in `~/.we/ext-config/voice.yaml`
  and via `we voice-shortcuts*`; changes apply after a TUI restart).
- `/voice-level` checks input level without a model turn.
  `we-voice-helper --self-test` runs offline, without a microphone, player, or
  model weights.
- `we-voice-helper doctor` never opens audio devices. `ok: true` in the JSON report means Linux, working FFmpeg, VAD-capable `whisper-cli`, eSpeak NG, and the
  selected player were found, and the selected model (`base` or `small`) and
  Silero VAD hashes match; otherwise `ok: false` and `issues` are reported (exit code 0 so the extension can display it).
  Override the checked files with `--model-path` and `--vad-model`, and the
  player with `--player`. A `null` whisper version is expected if the CLI does
  not report one but VAD support was detected. For audio failures, separately
  check the local PulseAudio/PipeWire or ALSA session and selected route.

The helper does not send audio over the network, download weights, or log
speech. Manually sending transcribed text makes a normal `we` request: it can
reach the configured remote LLM and is subject to its normal costs and
retention rules. Read-aloud does not make a second LLM request.

## Setup commands / Команды установки

Debian / Ubuntu:

```sh
sudo apt install python3 ffmpeg espeak-ng pulseaudio-utils alsa-utils curl
# Optional native PipeWire player / Необязательный плеер PipeWire:
sudo apt install pipewire-bin
```

Arch Linux:

```sh
sudo pacman -S python ffmpeg espeak-ng libpulse alsa-utils curl
# Optional native PipeWire player / Необязательный плеер PipeWire:
sudo pacman -S pipewire
```

Install one way / Выберите один способ:

```sh
mkdir -p "$HOME/.we/ext"
cp -R extensions/voice "$HOME/.we/ext/"
```

```sh
we ext pack extensions/voice
we ext install voice-0.1.0.we-pack
we ext install voice-0.1.0.we-pack --yes
```

Install the helper and ensure the directory is on `PATH` when starting `we` /
Установите помощник и добавьте каталог в `PATH` при запуске `we`:

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 "$HOME/.we/ext/voice/voice_helper.py" "$HOME/.local/bin/we-voice-helper"
export PATH="$HOME/.local/bin:$PATH"
```

Pinned weights and SHA-256 (RS-0066) / Закреплённые веса и SHA-256 (RS-0066):

```sh
(
    set -eu
    umask 077
    cache="$HOME/.cache/we-voice"
    mkdir -p "$cache"
    cd "$cache"
    verify_download() {
        curl -fLsS --connect-timeout 10 --max-time 1800 "$1" -o "$2.part"
        printf '%s  %s\n' "$3" "$2.part" | sha256sum -c
        mv "$2.part" "$2"
    }
    whisper=https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1
    vad=https://huggingface.co/ggml-org/whisper-vad/resolve/9ffd54a1e1ee413ddf265af9913beaf518d1639b
    verify_download "$whisper/ggml-base.bin?download=true" ggml-base.bin \
        60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe
    # Optional: remove the comment to use the small profile / Необязательный профиль small:
    # verify_download "$whisper/ggml-small.bin?download=true" ggml-small.bin 1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b
    verify_download "$vad/ggml-silero-v6.2.0.bin?download=true" ggml-silero-v6.2.0.bin \
        2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987
)
```

Run from any workspace and restart the TUI / Выполните в любом рабочем
каталоге и перезапустите TUI:

```sh
we-voice-helper doctor
```

Manual `we permissions allow` rules are not needed for the unique user
installation: declared capabilities are granted automatically and only explicit
`deny`/`ask` rules can block them. / Ручные правила `we permissions allow` для
уникальной пользовательской установки не нужны: объявленные возможности
выдаются автоматически, блокировать их могут только явные `deny`/`ask`.
