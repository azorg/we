// File: "library_test.go"

package detect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/redact/transform"
)

func Test_LoadJSONYAMLAndTXT(t *testing.T) {
	yamlData := []byte(`version: 1
name: sample
templates:
  - id: doc
    kind: PASSPORT
    pattern: 'документ ([0-9]{4})'
    capture: 1
    replace:
      kind: chars
      classes:
        "0-9": "0-9"
      preserve: " "
`)
	lib, err := Load(yamlData, "yaml")
	if err != nil {
		t.Fatalf("Load yaml: %v", err)
	}
	if lib.Name != "sample" || len(lib.Templates) != 1 || lib.Templates[0].Kind != "PASSPORT" {
		t.Fatalf("yaml library = %+v", lib)
	}
	if lib.Templates[0].Capture == nil || !lib.Templates[0].Capture.IsSet() || lib.Templates[0].Capture.Group() != 1 {
		t.Fatalf("yaml capture = %+v", lib.Templates[0].Capture)
	}

	jsonData := []byte(`{"version":1,"templates":[{"id":"mail","kind":"EMAIL","pattern":"[a-z]+@[a-z]+\\.[a-z]{2,}","replace":{"kind":"email"}}]}`)
	lib2, err := Load(jsonData, "json")
	if err != nil {
		t.Fatalf("Load json: %v", err)
	}
	if len(lib2.Templates) != 1 || lib2.Templates[0].ID != "mail" {
		t.Fatalf("json library = %+v", lib2)
	}

	txtData := []byte("# comment\nSECRET\tmy-token-123\nCUSTOM\tID-([0-9]{4})\t1\tdigits\n")
	lib3, err := Load(txtData, "txt")
	if err != nil {
		t.Fatalf("Load txt: %v", err)
	}
	if len(lib3.Templates) != 2 {
		t.Fatalf("txt templates = %d", len(lib3.Templates))
	}
	if lib3.Templates[0].Capture == nil || lib3.Templates[0].Capture.Name() != DefaultCaptureName {
		t.Fatalf("txt literal capture = %+v", lib3.Templates[0].Capture)
	}
	if lib3.Templates[1].Capture == nil || lib3.Templates[1].Capture.Group() != 1 {
		t.Fatalf("txt regex capture = %+v", lib3.Templates[1].Capture)
	}
}

func Test_LoadRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name string
		data string
		fmt  string
	}{
		{"unknown-yaml-key", "version: 1\ntemplates:\n  - id: x\n    kind: SECRET\n    pattern: 'a'\n    extra: 1\n", "yaml"},
		{"unknown-json-key", `{"version":1,"templates":[{"id":"x","kind":"SECRET","pattern":"a","extra":1}]}`, "json"},
		{"bad-regex", `{"version":1,"templates":[{"id":"x","kind":"SECRET","pattern":"("}]}`, "json"},
		{"dup-id", `{"version":1,"templates":[{"id":"x","kind":"SECRET","pattern":"a"},{"id":"x","kind":"SECRET","pattern":"b"}]}`, "json"},
		{"no-kind", `{"version":1,"templates":[{"id":"x","pattern":"a"}]}`, "json"},
		{"no-pattern", `{"version":1,"templates":[{"id":"x","kind":"SECRET"}]}`, "json"},
		{"bad-format", "x", "xml"},
		{"bad-capture", `{"version":1,"templates":[{"id":"x","kind":"SECRET","pattern":"(a)","captures":[9]}]}`, "json"},
		{"both-capture", `{"version":1,"templates":[{"id":"x","kind":"SECRET","pattern":"(a)","capture":1,"captures":[1]}]}`, "json"},
		{"unknown-validator", `{"version":1,"templates":[{"id":"x","kind":"SECRET","pattern":"a","validators":["nope"]}]}`, "json"},
		{"bad-rule", `{"version":1,"templates":[{"id":"x","kind":"SECRET","pattern":"a","replace":{"kind":"nope"}}]}`, "json"},
		{"bad-txt", "ONLYONE\n", "txt"},
	}
	for _, tc := range cases {
		lib, err := Load([]byte(tc.data), tc.fmt)
		if err != nil {
			continue
		}
		if _, err := Compile(lib, nil); err == nil {
			t.Errorf("%s: expected load or compile error", tc.name)
		}
	}
}

func Test_LoadFileRejectsSymlinkAndAcceptsRegular(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"templates":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err != nil {
		t.Fatalf("LoadFile regular: %v", err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := LoadFile(link); err == nil {
		t.Errorf("LoadFile must reject symlink")
	}
}

func Test_ScanCapturesValidatorsAndContext(t *testing.T) {
	lib := Library{Version: 1, Templates: []Template{
		{
			ID:      "ctx",
			Kind:    "CUSTOM",
			Pattern: `KEY:(\d{4})`,
			Capture: &Capture{set: true, group: 1},
			Context: &ContextSpec{Window: 16, BeforeAny: []string{"prefix"}},
		},
		{
			ID:      "multi",
			Kind:    "PASSPORT",
			Pattern: `(?P<a>\d{2})-(?P<b>\d{4})`,
			Captures: []Capture{
				{set: true, name: "a"},
				{set: true, name: "b"},
			},
		},
	}}
	c, err := Compile(lib, nil)
	if err != nil {
		t.Fatal(err)
	}
	matches := c.Scan("prefix KEY:1234 and KEY:5678", ScanOptions{})
	if len(matches) != 1 || matches[0].Value != "1234" {
		t.Fatalf("context matches = %+v", matches)
	}
	m2 := c.Scan("12-3456", ScanOptions{})
	if len(m2) != 2 || m2[0].Value != "12" || m2[1].Value != "3456" {
		t.Fatalf("multi capture matches = %+v", m2)
	}
}

func Test_DictionaryTemplate(t *testing.T) {
	lib := Library{
		Version: 1,
		Templates: []Template{{
			ID:         "names",
			Kind:       "FIO",
			Dictionary: "names",
			Replace:    transform.Rule{Kind: "dictionary", Dictionary: "names"},
		}},
		Dictionaries: map[string][]string{"names": {"Иван", "Пётр"}},
	}
	c, err := Compile(lib, nil)
	if err != nil {
		t.Fatal(err)
	}
	matches := c.Scan("сказал Иван вчера", ScanOptions{})
	if len(matches) != 1 || matches[0].Value != "Иван" {
		t.Fatalf("dictionary matches = %+v", matches)
	}
	if got := c.Scan("Иванов", ScanOptions{}); len(got) != 0 {
		t.Fatalf("dictionary must respect word boundaries: %+v", got)
	}
}

func Test_ValidatorRegistryCoversEmbedded(t *testing.T) {
	lib := Embedded()
	for _, tpl := range lib.Templates {
		for _, name := range tpl.Validators {
			if _, ok := validatorRegistry[name]; !ok {
				t.Errorf("template %s references unknown validator %s", tpl.ID, name)
			}
		}
	}
	names := ValidatorNames()
	if len(names) < 20 || !strings.Contains(strings.Join(names, ","), "inn") {
		t.Errorf("validator names = %v", names)
	}
}

func Test_ContextWindowHelpers(t *testing.T) {
	text := "abc привет"
	if got := windowBefore(text, len(text), 3); got != "вет" {
		t.Errorf("windowBefore = %q", got)
	}
	if got := windowAfter("привет abc", 0, 6); got != "привет" {
		t.Errorf("windowAfter = %q", got)
	}
}

func Test_WriteEmbeddedYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "redaction-templates.yaml")
	if err := WriteEmbeddedYAML(path); err != nil {
		t.Fatalf("WriteEmbeddedYAML: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != EmbeddedYAML() {
		t.Errorf("written templates differ from embedded YAML")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("templates mode = %v err=%v, want 0600", info.Mode().Perm(), err)
	}
	if lib, err := LoadFile(path); err != nil || len(lib.Templates) == 0 {
		t.Errorf("written templates do not load: %v (%d)", err, len(lib.Templates))
	}
	link := filepath.Join(dir, "link.yaml")
	if err := os.Symlink(path, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := WriteEmbeddedYAML(link); err == nil {
		t.Errorf("WriteEmbeddedYAML must reject a symlink target")
	}
}

// EOF: "library_test.go"
