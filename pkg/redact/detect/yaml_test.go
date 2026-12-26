// File: "yaml_test.go"

package detect

import (
	"testing"
)

func Test_ParseYAMLSubset(t *testing.T) {
	data := []byte(`# comment
version: 1
name: "demo \u0041"
enabled: true
items:
  - id: one
    kind: EMAIL
    capture: secret
    classes: ["a", "b"]
    nested:
      key: 'single ''quoted'''
      "quoted-key": value # trailing comment
  - plain
  - 42
  - null
empty: []
flow: {a: 1, b: "two"}
`)
	v, err := parseYAML(data)
	if err != nil {
		t.Fatalf("parseYAML: %v", err)
	}
	root, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("root = %T", v)
	}
	if root["version"] != int64(1) {
		t.Errorf("version = %#v", root["version"])
	}
	if root["name"] != "demo A" {
		t.Errorf("name = %#v", root["name"])
	}
	items, ok := root["items"].([]any)
	if !ok || len(items) != 4 {
		t.Fatalf("items = %#v", root["items"])
	}
	first := items[0].(map[string]any)
	if first["id"] != "one" || first["kind"] != "EMAIL" || first["capture"] != "secret" {
		t.Errorf("first item = %#v", first)
	}
	nested := first["nested"].(map[string]any)
	if nested["key"] != "single 'quoted'" || nested["quoted-key"] != "value" {
		t.Errorf("nested = %#v", nested)
	}
	if items[1] != "plain" || items[2] != int64(42) || items[3] != nil {
		t.Errorf("scalar items = %#v", items)
	}
	flow := root["flow"].(map[string]any)
	if flow["a"] != int64(1) || flow["b"] != "two" {
		t.Errorf("flow = %#v", flow)
	}
}

func Test_ParseYAMLErrors(t *testing.T) {
	cases := []string{
		"a: 1\na: 2\n",
		"a:\n\tb: 1\n",
		"a: [1, 2\n",
		"a: 'unterminated\n",
		"  a: 1\nb: 2\n",
	}
	for _, tc := range cases {
		if _, err := parseYAML([]byte(tc)); err == nil {
			t.Errorf("expected YAML error for %q", tc)
		}
	}
}

func Test_ParseYAMLIndentlessSequence(t *testing.T) {
	v, err := parseYAML([]byte("templates:\n- id: a\n  kind: X\nafter: 1\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	root := v.(map[string]any)
	items, ok := root["templates"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("templates = %#v", root["templates"])
	}
	if root["after"] != int64(1) {
		t.Errorf("after = %#v", root["after"])
	}
}

// EOF: "yaml_test.go"
