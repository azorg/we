// File: "i18n_test.go"

package i18n

import (
	"strings"
	"testing"
)

func TestResolveAndCatalogCompleteness(t *testing.T) {
	t.Setenv("WE_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "")
	if Resolve("ru") != RU || Resolve("en") != EN || Resolve("auto") != EN {
		t.Errorf("Resolve explicit/empty = %q/%q/%q", Resolve("ru"), Resolve("en"), Resolve("auto"))
	}
	t.Setenv("LANG", "ru_RU.UTF-8")
	if Resolve("auto") != RU {
		t.Errorf("Resolve LANG ru = %q", Resolve("auto"))
	}
	t.Setenv("WE_LANG", "en")
	if Resolve("auto") != EN {
		t.Errorf("Resolve WE_LANG override = %q", Resolve("auto"))
	}
	en, ru := Catalog(EN), Catalog(RU)
	if len(en) != len(ru) {
		t.Errorf("catalog sizes differ: en=%d ru=%d", len(en), len(ru))
	}
	for k := range en {
		if strings.TrimSpace(ru[k]) == "" {
			t.Errorf("RU catalog missing key %q", k)
		}
	}
	if T(RU, "help.commands") == T(EN, "help.commands") {
		t.Errorf("RU translation not used for help.commands")
	}
	if got := T(RU, "line.banner", "1.2.3"); !strings.Contains(got, "1.2.3") {
		t.Errorf("format args not applied: %q", got)
	}
	if T(EN, "missing.key") != "missing.key" {
		t.Errorf("missing key fallback = %q", T(EN, "missing.key"))
	}
}

func TestLocalePrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, setting, weLang, all, messages, lang string
		want                                       Lang
	}{
		{"explicit", " РУССКИЙ ", "english", "en_US", "en_GB", "en_US", RU},
		{"application override", "auto", " ENGLISH ", "ru_RU", "ru_RU", "ru_RU", EN},
		{"LC_ALL", "unsupported", "unknown", " EN_GB.UTF-8 ", "ru_RU", "ru_RU", EN},
		{"LC_MESSAGES", "auto", "", "C", "ru_RU.UTF-8", "en_US", RU},
		{"LANG", "auto", "", "C", "POSIX", "en_US.UTF-8", EN},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WE_LANG", tc.weLang)
			t.Setenv("LC_ALL", tc.all)
			t.Setenv("LC_MESSAGES", tc.messages)
			t.Setenv("LANG", tc.lang)
			if got := Resolve(tc.setting); got != tc.want {
				t.Errorf("Resolve(%q) = %q, want %q", tc.setting, got, tc.want)
			}
		})
	}
}

func TestCatalogKeysAndIsolation(t *testing.T) {
	t.Setenv("WE_LANG", "ru")
	if got := T(Auto, "lang.status", "auto", "ru"); got != "язык: auto (активный: ru; доступно: auto, ru, en)" {
		t.Errorf("auto translation = %q", got)
	}
	catalog := Catalog(Auto)
	keys := Keys()
	if len(keys) == 0 || len(keys) != len(catalog) {
		t.Fatalf("Keys = %q, catalog size = %d", keys, len(catalog))
	}
	for i, key := range keys {
		if catalog[key] == "" || (i > 0 && keys[i-1] >= key) {
			t.Errorf("unexpected key at index %d: %q (all keys: %q)", i, key, keys)
		}
	}
	if got := catalog["help.commands"]; got != "Commands:" {
		t.Errorf("auto catalog should fall back to English, got %q", got)
	}
	catalog["help.commands"] = "modified locally"
	if got := T(EN, "help.commands"); got != "Commands:" {
		t.Errorf("mutating the returned catalog changed translation to %q", got)
	}
}

// EOF: "i18n_test.go"
