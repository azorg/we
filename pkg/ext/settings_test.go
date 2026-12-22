// File: "settings_test.go"

package ext

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const settingsManifest = `name: demo
version: 1.0.0
api_version: "1"
runtime: lua
description: Test
entry: main.lua
config:
  count: {type: integer, minimum: 0, maximum: 10, default: 0}
  flag: {type: boolean, default: false}
  label: {type: string, default: ""}
  scale: {type: number, default: 1.5, enum: [1.5, 2]}
`

func TestSettingsManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("error('not run')"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		"type: integer, default: 11, maximum: 10",
		"type: number, default: 2, minimum: 3",
		"type: string, default: false",
		"type: boolean",
		"type: bogus, default: 1",
		"type: integer, default: 9007199254740993",
		"type: number, default: 3, enum: [1, 2]",
		"type: string, default: x, extra: true",
		"type: integer, default: 1, default: 2",
		"type: integer, default: 1, enum: [1,1]",
	} {
		if err := os.WriteFile(ManifestPath(dir), []byte(settingsManifest+"  bad: {"+rule+"}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, ds, err := Lint(dir); err == nil && len(ds) == 0 {
			t.Errorf("accepted %s", rule)
		}
	}
}

func TestSettingsJSON(t *testing.T) {
	const prefix = `{"name":"demo","version":"1.0.0","description":"test","api_version":"1","runtime":"lua","entry":"main.lua","config":{"key":`
	if _, err := decodeManifest("manifest.json", []byte(prefix+`{"type":"integer","default":1,"default":2}}}`)); err == nil {
		t.Fatal("duplicate default accepted")
	}
	m, err := decodeManifest("manifest.json", []byte(prefix+`{"type":"boolean","default":false}}}`))
	if err != nil || len(Validate(m)) != 0 {
		t.Fatal(err, Validate(m))
	}
}

func TestLuaSettings(t *testing.T) {
	dir, _ := makeLuaExt(t, `function invoke(name,args)
 local schema=we.settings.schema()
 schema.count.default=8
 assert(we.settings.schema().count.default==0)
 assert(we.settings.get("flag")==false and we.settings.get("label")=="")
 assert(not pcall(we.settings.set,"count",11))
 assert(not pcall(we.settings.get,"missing"))
 if name=="set" then we.settings.set("count",4) end
 return we.settings.get("count")
end`)
	for _, write := range []bool{false, true} {
		body := settingsManifest
		if write {
			body += "permissions: {settings-write: true}\n"
		}
		if err := os.WriteFile(ManifestPath(dir), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		m, ds, err := Lint(dir)
		if err != nil || len(ds) != 0 {
			t.Fatal(err, ds)
		}
		rt, err := StartLua(dir, m, LuaOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = rt.Invoke(context.Background(), "set", nil)
		if (err == nil) != write {
			t.Fatal(write, err)
		}
		raw, err := rt.Invoke(context.Background(), "read", nil)
		rt.Close()
		if err != nil || map[bool]string{false: "0", true: "4"}[write] != string(raw) {
			t.Fatal(string(raw), err)
		}
	}
}

func TestSettingsStore(t *testing.T) {
	dir := t.TempDir()
	m, err := decodeManifest("manifest.yaml", []byte(settingsManifest))
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewSettings(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewSettings(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	go func() { done <- a.Set("flag", true) }()
	go func() { done <- b.Set("label", "false") }()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	for k, want := range map[string]any{"label": "false", "flag": true} {
		v, src, err := a.Get(k)
		if err != nil || v != want || src != "user" {
			t.Fatal(k, v, src, err)
		}
	}
	path := filepath.Join(dir, "ext-config", "demo.yaml")
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0600 {
		t.Fatal(fi, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "ext-config", "demo.json")
	if err := os.WriteFile(path, []byte(`{"flag":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.Set("count", 2); err != nil {
		t.Fatal(err)
	}
	if v, _, err := b.Get("count"); err != nil || v != float64(2) {
		t.Fatal(v, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", path); err != nil {
		t.Skip(err)
	}
	if err := a.Set("count", 3); err == nil {
		t.Fatal("followed settings symlink")
	}
}

func TestSettingsBeepMigration(t *testing.T) {
	dir := t.TempDir()
	m, err := LoadManifest(ManifestPath(beepExtensionDir))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "ext-state"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "ext-state", "beep.json")
	old := `{"volume":123,"other":"keep"}`
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := NewSettings(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want float64, source string) {
		t.Helper()
		v, src, err := store.Get("volume")
		if err != nil || v != want || src != source {
			t.Fatal(v, src, err)
		}
	}
	check(123, "legacy")
	if err := store.Set("volume", 0); err != nil {
		t.Fatal(err)
	}
	check(0, "user")
	if err := store.Set("volume", nil); err != nil {
		t.Fatal(err)
	}
	check(65536, "default")
	if b, err := os.ReadFile(path); err != nil || string(b) != old {
		t.Fatal("legacy state changed")
	}
}

func TestSettingsBeepLivePlayback(t *testing.T) {
	h := newBeepHarness(t, nil)
	home := t.TempDir()
	rt, err := StartLua(beepExtensionDir, h.rt.man, LuaOptions{SettingsDir: home, Capabilities: h.rt.opts.Capabilities})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	h.rt = rt
	h.register()
	store, err := NewSettings(home, rt.man)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set("volume", 0); err != nil {
		t.Fatal(err)
	}
	h.invoke()
	if log := h.paplayLog(); !strings.Contains(log, "[--volume=0]") {
		t.Fatal(log)
	}
	if err := store.Set("volume", nil); err != nil {
		t.Fatal(err)
	}
	h.invoke()
	if log := h.paplayLog(); !strings.Contains(log, "[--volume=65536]") {
		t.Fatal(log)
	}
}

// EOF: "settings_test.go"
