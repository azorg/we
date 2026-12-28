// File: "i18n.go"

// Package i18n provides the RU/EN interface catalogs and locale detection
// (D-40, REQ-UX-001). Code/error keys remain stable English identifiers;
// catalogs provide localized user-facing text with English fallback.
package i18n

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Lang is an interface language code or the auto selector.
type Lang string

// Normalize returns auto, ru or en for raw (unknown values map to auto).
func Normalize(raw string) Lang {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ru", "russian", "рус", "русский":
		return RU
	case "en", "english", "англ", "английский":
		return EN
	default:
		return Auto
	}
}

// Resolve resolves the configured language (auto/ru/en) using WE_LANG and
// locale environment variables. Unknown/empty settings fall back to auto.
func Resolve(setting string) Lang {
	if l := Normalize(setting); l != Auto {
		return l
	}
	if l := Normalize(os.Getenv("WE_LANG")); l != Auto {
		return l
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if v == "" {
			continue
		}
		if strings.Contains(v, "ru") {
			return RU
		}
		if strings.Contains(v, "en") {
			return EN
		}
	}
	return DefaultLang
}

var catalogs = map[Lang]map[string]string{
	EN: {
		"provider_retry.cli":     "Provider unavailable; retrying in %s.",
		"provider_retry.status":  "Provider unavailable; retry in %s",
		"provider_retry.cancel":  "Esc: abort",
		"provider_retry.restart": "Restart we to apply provider auto-resume changes.",

		"link.copy":           "Copy link (Alt+L)",
		"link.picker":         "Copy link: ↑/↓ Enter Esc ·",
		"image.picker":        "Load photo: ↑/↓ Enter Esc ·",
		"image.load":          "[Load photo (Alt+I)]",
		"image.loading":       "[Loading photo…]",
		"image.retry":         "[Load failed · retry (Alt+I)]",
		"image.timeout":       "[Load timed out · retry (Alt+I)]",
		"image.unsupported":   "[Image too large or unsupported · retry (Alt+I)]",
		"image.invalid":       "[Invalid image · retry (Alt+I)]",
		"welcome.brief":       "Type /help for commands, /hotkeys for keys; Enter submit, Ctrl+J newline, Esc clear, Ctrl+C/Ctrl+D exit.",
		"line.banner":         "we %s — line mode (non-TTY); type /help",
		"compact.working":     "Compacting context…",
		"compact.cancelling":  "Cancelling compaction…",
		"compact.cancel_hint": "[%s cancel]",
		"compact.cancelled":   "Compaction cancelled",
		"shortcut.failed":     "Extension shortcut failed or is busy.",
		"compact.wait":        "Compaction is in progress; wait or cancel it first.",
		"regular.banner":      "we %s — regular mode (native scrollback); type /help",
		"priv_guard.usage":    "usage: %s",
		"priv_guard.on":       "priv-guard: ON",
		"priv_guard.off":      "priv-guard: OFF",
		"priv_guard.warning":  "warning: priv-guard is OFF for this process",
		"help.commands":       "Commands:",
		"help.editor_keys":    "Editor keys: Enter=send, Ctrl+J=newline (\\+Enter too), Esc=clear/abort, Ctrl+C=clear/exit, Ctrl+D=delete/exit,",
		"help.editor_keys_2":  "  arrows/Home/End/Ctrl+A/E/B/F=move, Ctrl+W/Alt+Backspace=delete word, Ctrl+U/K=delete line, Ctrl+Y=yank, Ctrl+V=paste (files/image/text),",
		"help.editor_keys_3":  "  Up/Down=history, Tab=complete /commands and @files, PgUp/PgDn=scroll transcript, Shift+Tab=thinking.",
		"help.help_hint":      "Use /help <command> or /<command> --help for command details without executing it.",
		"help.command":        "Command:",
		"help.usage":          "Usage:",
		"help.description":    "Description:",
		"help.arguments":      "Arguments:",
		"help.arguments_none": "Arguments: none",
		"help.examples":       "Examples:",
		"settings.title":      "Settings (type a number, 0/q = back):",
		"lang.status":         "language: %s (resolved: %s; available: auto, ru, en)",
		"lang.usage":          "usage: /lang [auto|ru|en]",
		"lang.applied":        "language: %s",
		"lang.invalid":        "error: invalid language %q (auto|ru|en)",
	},
	RU: {
		"provider_retry.cli":     "Провайдер недоступен; повтор через %s.",
		"provider_retry.status":  "Провайдер недоступен; повтор через %s",
		"provider_retry.cancel":  "Esc: отмена",
		"provider_retry.restart": "Перезапустите we, чтобы применить настройки автоповтора провайдера.",

		"link.copy":           "Копировать ссылку (Alt+L)",
		"link.picker":         "Копировать ссылку: ↑/↓ Enter Esc ·",
		"image.picker":        "Загрузить фото: ↑/↓ Enter Esc ·",
		"image.load":          "[Загрузить фото (Alt+I)]",
		"image.loading":       "[Фото загружается…]",
		"image.retry":         "[Не загрузилось · повторить (Alt+I)]",
		"image.timeout":       "[Таймаут загрузки · повторить (Alt+I)]",
		"image.unsupported":   "[Слишком большое или неподдерживаемое изображение · повторить (Alt+I)]",
		"image.invalid":       "[Повреждённое изображение · повторить (Alt+I)]",
		"welcome.brief":       "Введите /help для команд, /hotkeys для клавиш; Enter — отправить, Ctrl+J — новая строка, Esc — очистить, Ctrl+C/Ctrl+D — выход.",
		"line.banner":         "we %s — построчный режим (без TTY); введите /help",
		"compact.working":     "Сжатие контекста…",
		"compact.cancelling":  "Отмена сжатия…",
		"compact.cancel_hint": "[%s: отмена]",
		"compact.cancelled":   "Сжатие отменено",
		"shortcut.failed":     "Обработчик сочетания клавиш занят или завершился с ошибкой.",
		"compact.wait":        "Идёт сжатие контекста; дождитесь завершения или отмените его.",
		"regular.banner":      "we %s — обычный режим (нативный scrollback); введите /help",
		"priv_guard.usage":    "использование: %s",
		"priv_guard.on":       "priv-guard: ON",
		"priv_guard.off":      "priv-guard: OFF",
		"priv_guard.warning":  "предупреждение: priv-guard выключен (OFF) до завершения процесса",
		"help.commands":       "Команды:",
		"help.editor_keys":    "Клавиши редактора: Enter — отправить, Ctrl+J — новая строка (\\+Enter тоже), Esc — очистить/прервать, Ctrl+C — очистить/выход, Ctrl+D — удалить/выход,",
		"help.editor_keys_2":  "  стрелки/Home/End/Ctrl+A/E/B/F — движение, Ctrl+W/Alt+Backspace — удалить слово, Ctrl+U/K — удалить строку, Ctrl+Y — вставить, Ctrl+V — вставка файлов/изображений/текста,",
		"help.editor_keys_3":  "  Up/Down — история, Tab — дополнение /команд и @файлов, PgUp/PgDn — прокрутка, Shift+Tab — thinking.",
		"help.help_hint":      "Используйте /help <команда> или /<команда> --help для справки без выполнения.",
		"help.command":        "Команда:",
		"help.usage":          "Использование:",
		"help.description":    "Описание:",
		"help.arguments":      "Аргументы:",
		"help.arguments_none": "Аргументы: нет",
		"help.examples":       "Примеры:",
		"settings.title":      "Настройки (введите номер, 0/q = назад):",
		"lang.status":         "язык: %s (активный: %s; доступно: auto, ru, en)",
		"lang.usage":          "использование: /lang [auto|ru|en]",
		"lang.applied":        "язык: %s",
		"lang.invalid":        "ошибка: неверный язык %q (auto|ru|en)",
	},
}

// T returns the localized string for key, formatting args when present.
// It falls back to English and then to the key itself.
func T(lang Lang, key string, args ...any) string {
	l := Normalize(string(lang))
	if l == Auto {
		l = Resolve("auto")
	}
	format := func(v string) string {
		if len(args) == 0 {
			return v
		}
		return fmt.Sprintf(v, args...)
	}
	if v, ok := catalogs[l][key]; ok {
		return format(v)
	}
	if v, ok := catalogs[EN][key]; ok {
		return format(v)
	}
	return key
}

// Catalog returns a copy of the catalog for lang (English fallback).
func Catalog(lang Lang) map[string]string {
	l := Normalize(string(lang))
	if l == Auto {
		l = EN
	}
	out := map[string]string{}
	for k, v := range catalogs[EN] {
		out[k] = v
	}
	for k, v := range catalogs[l] {
		out[k] = v
	}
	return out
}

// Keys returns sorted catalog keys.
func Keys() []string {
	keys := make([]string, 0, len(catalogs[EN]))
	for k := range catalogs[EN] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// EOF: "i18n.go"
