---
name: voice
description: Local Linux voice extension setup and troubleshooting (RU/EN)
disable-model-invocation: true
---

# Voice — русский

Локальная диктовка RU/EN в TUI `we` и опциональное чтение размеченных итоговых
ответов. Первый срез — только Linux; Windows не поддерживается. Проверки без
устройств не подтверждают работу живого микрофона и динамиков.

## Установка

Нужны Python 3.10+, FFmpeg, `whisper-cli` с поддержкой Silero VAD (например,
[whisper.cpp v1.8.2](https://github.com/ggml-org/whisper.cpp/tree/4979e04f5dcaccb36057e059bbaed8a2f5288315)),
проверенные веса Whisper и VAD, eSpeak NG и один локальный проигрыватель.
Для PulseAudio или PipeWire-Pulse выберите `paplay`, для ALSA — `aplay`, для
чистого PipeWire — `pw-play`. Установите `whisper-cli` отдельно и добавьте его
в `PATH`. Для синтеза без диктовки `whisper-cli` и веса не нужны. Piper —
необязательная альтернатива: укажите путь к доверенному CLI и локальной модели
`.onnx` с соседним `.onnx.json`. Проверьте лицензии движка, весов и корпусов
отдельно; веса в комплект не входят.

**Пакеты и команды установки** — в [общем блоке ниже](#setup-commands--команды-установки).
Запускайте из корня репозитория. При пакетной установке сначала просмотрите хеш,
подпись и права, потом подтвердите. Держите `we-voice-helper` в доверенном
каталоге `PATH`, не в каталоге проекта. Проверьте SHA-256 загруженных моделей
до запуска; `base` — быстрый профиль, `small` — необязательный более медленный. Piper необязателен и требует явного SHA-256 весов (`piper-sha256`).

**Права.** Выполните проектные разрешения из общего блока в рабочем каталоге,
где будете использовать голос. Для булевых разрешений ресурс — точный путь
установленного расширения, а не `true`. Списки `exec: [we-voice-helper]`,
`request-append: [context]`, `secrets: [HOME, XDG_RUNTIME_DIR, PULSE_SERVER]`
и булево `settings-write: true` уже заданы в манифесте: отдельных правил
`we permissions allow` для них не требуется. Не разрешайте произвольный
`exec`, сеть или доступ к хранилищу. Автоотправка не входит в этот срез; права `editor-submit` нет.

## Использование и диагностика

- `/voice-settings` показывает параметры и диагностику; изменяйте их через `/ext config voice` (язык, модель, устройство, голос, клавиши, лимит до 240 с). Смена сочетаний применяется после перезапуска TUI.
- `/voice` или `Alt+V` — начать или остановить запись. После лимита
  `Alt+V` подтверждает распознавание; готовый текст `Alt+V` вставляет в текущий
  редактор в позицию курсора с undo, не затирая черновик. Проверьте и исправьте черновик, затем отправьте вручную.
  `/voice-stop` или `Alt+X` — отмена.
- `/voice-read` или `Alt+R` — включить или выключить озвучивание. Читаются
  только абзацы успешного итогового ответа между отдельными строками
  `<!-- voice-v1:say -->` и `<!-- voice-v1:end -->` вне кода, HTML и цитат.
  Неразмеченные, неоднозначно размеченные и несовместимые точные форматы
  (например, JSON и патчи) не озвучиваются.
- `/voice-test-level` и `/voice-test-read` — отдельные проверки уровня и
  чтения без запроса к модели. `we-voice-helper --self-test` — автономная
  проверка без микрофона, проигрывателя и весов.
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

Local RU/EN dictation in the `we` TUI and optional playback of marked final
replies. The first slice is Linux-only; Windows is not supported. Offline
checks do not establish live microphone or speaker acceptance.

## Installation

Install Python 3.10+, FFmpeg, a Silero VAD-capable `whisper-cli` (for example,
[whisper.cpp v1.8.2](https://github.com/ggml-org/whisper.cpp/tree/4979e04f5dcaccb36057e059bbaed8a2f5288315)),
verified Whisper and VAD weights, eSpeak NG, and one local player. Use `paplay`
for PulseAudio or PipeWire-Pulse, `aplay` for ALSA, or `pw-play` for native
PipeWire. Install `whisper-cli` separately and put it on `PATH`. Read-aloud
alone needs neither `whisper-cli` nor its weights. Piper is optional: configure a trusted local CLI, an `.onnx` model with its adjacent `.onnx.json`, and its expected SHA-256 digest (`piper-sha256`). Check
the engine, model, and dataset licenses separately; no weights are bundled.

See the [shared setup commands below](#setup-commands--команды-установки).
Run installation commands from the repository root. For a pack install, review
the hash, signature status, and permissions before approving. Keep
`we-voice-helper` in a trusted directory on `PATH`, not in your project.
Verify the downloaded SHA-256 hashes before use. `base` is the fast profile;
`small` is an optional slower profile.

**Permissions.** Run the project grants below from the workspace where you
will use voice. For boolean capabilities, the resource is the exact installed
extension directory, not `true`. The manifest already declares the lists
`exec: [we-voice-helper]`, `request-append: [context]`, and
`secrets: [HOME, XDG_RUNTIME_DIR, PULSE_SERVER]`, plus `settings-write: true`;
these do not need separate `we permissions allow` rules. Do not grant arbitrary
execution, networking, or storage. Automatic sending is not part of this slice; no `editor-submit` grant is declared.

## Usage and troubleshooting

- `/voice-settings` shows settings and diagnostics; change them with `/ext config voice` (language, model, devices, voice, shortcuts, limit up to 240 s). Shortcut changes apply after restarting the TUI.
- `/voice` or `Alt+V` starts or stops recording. At the limit, `Alt+V` confirms
  recognition; when the text is ready, `Alt+V` inserts it at the cursor with undo without overwriting the draft.
  Review and edit the draft, then send it manually. `/voice-stop` or `Alt+X`
  cancels.
- `/voice-read` or `Alt+R` toggles playback. Only paragraphs in a successful
  final reply between standalone `<!-- voice-v1:say -->` and
  `<!-- voice-v1:end -->` lines, outside code, HTML and quotes, can be spoken.
  Unmarked replies, ambiguous markup, and incompatible exact formats (such
  as JSON or patches) are not spoken.
- `/voice-test-level` and `/voice-test-read` check input level and playback
  independently without a model turn. `we-voice-helper --self-test` runs
  offline, without a microphone, player, or model weights.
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

Run from your workspace and restart the TUI / Выполните в рабочем каталоге и
перезапустите TUI:

```sh
voice_ext="$HOME/.we/ext/voice"
we permissions allow session-tasks --scope project --resource "$voice_ext"
we permissions allow session-timers --scope project --resource "$voice_ext"
we permissions allow editor-write --scope project --resource "$voice_ext"
we-voice-helper doctor
```
