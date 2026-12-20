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

// EOF: "i18n_test.go"
