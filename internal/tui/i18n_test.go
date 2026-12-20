// File: "i18n_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestLanguageCommandAndTranslations(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Setenv("WE_LANG", "")
	cfg := config.Default()
	s := &session{opts: Options{WorkDir: t.TempDir(), Config: cfg}, cfg: cfg, lang: "en"}
	if out := s.handleCommand("/lang ru"); !strings.Contains(out, "язык: ru") || s.language() != "ru" {
		t.Fatalf("/lang ru = %q lang=%q", out, s.language())
	}
	if !strings.Contains(strings.Join(s.startupWelcomeLines(false), "\n"), "Введите /help для команд") {
		t.Errorf("RU welcome brief missing")
	}
	if !strings.Contains(s.helpText(), "Команды:") || !strings.Contains(s.helpText(), "Клавиши редактора") {
		t.Errorf("RU help text not translated:\n%s", s.helpText())
	}
	if !strings.Contains(s.settingsMenuText(), "Настройки") {
		t.Errorf("RU settings title missing")
	}
	if out := s.handleCommand("/lang"); !strings.Contains(out, "язык: ru") {
		t.Errorf("/lang status = %q", out)
	}
	if out := s.handleCommand("/lang bogus"); !strings.Contains(out, "неверный язык") {
		t.Errorf("/lang invalid = %q", out)
	}
	loaded, err := config.LoadFile("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.UI.Lang != "ru" {
		t.Errorf("ui.lang persisted = %q", loaded.UI.Lang)
	}
	if out := s.handleCommand("/lang en"); !strings.Contains(out, "language: en") || s.language() != "en" {
		t.Errorf("/lang en = %q lang=%q", out, s.language())
	}
}

// EOF: "i18n_test.go"
