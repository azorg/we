// File: "ext_settings.go"

package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/ext"
)

// installedSettings binds persistence to the user installation, never just its name.
func installedSettings(home, path string, m ext.Manifest) bool {
	root := filepath.Join(home, "ext")
	if !filepath.IsAbs(home) || filepath.Clean(path) != filepath.Join(root, m.Name) {
		return false
	}
	for _, dir := range []string{home, root, path} {
		fi, err := os.Lstat(dir)
		if err != nil || !fi.IsDir() {
			return false
		}
	}
	for _, file := range []string{ext.ManifestPath(path), filepath.Join(path, m.Entry)} {
		rel, err := filepath.Rel(path, file)
		if err != nil || !filepath.IsLocal(rel) {
			return false
		}
		resolved, err := filepath.EvalSymlinks(file)
		if err != nil || resolved != filepath.Clean(file) {
			return false
		}
	}
	return true
}

func userSettings(name string) (ext.Manifest, *ext.Settings, error) {
	var m ext.Manifest
	if strings.TrimSpace(name) != name {
		return m, nil, errors.New("invalid extension name")
	}
	if err := ext.ValidateName(name); err != nil {
		return m, nil, err
	}
	cfg, err := config.Load("")
	if err != nil {
		return m, nil, err
	}
	home := cfg.EffectiveAgentDir()
	path := filepath.Join(home, "ext", name)
	m, ds, err := ext.Lint(path)
	if err != nil || len(ds) != 0 || m.Name != name || m.Runtime != "lua" || !installedSettings(home, path, m) {
		return m, nil, errors.New("expected a valid installed Lua extension")
	}
	for _, it := range ext.List(extRootsWithConfig(cfg, "")...) {
		if it.Name == name && filepath.Clean(it.Path) != path {
			return m, nil, errors.New("ambiguous extension name")
		}
	}
	store, err := ext.NewSettings(home, m)
	return m, store, err
}

func extensionSettings(args []string) (string, error) {
	if len(args) < 1 || len(args) > 3 {
		return "", errors.New("usage: ext config NAME [KEY [VALUE] | --unset KEY]")
	}
	m, store, err := userSettings(args[0])
	if err != nil {
		return "", err
	}
	keys := slices.Sorted(maps.Keys(m.Config))
	if len(args) > 1 {
		key := args[1]
		if key == "--unset" || key == "-unset" {
			if len(args) != 3 {
				return "", errors.New("--unset requires a key")
			}
			key = args[2]
			err = store.Set(key, nil)
		} else if len(args) == 3 {
			value, e := m.Config.Parse(key, args[2])
			if e != nil {
				return "", e
			}
			err = store.Set(key, value)
		}
		if err != nil {
			return "", err
		}
		keys = []string{key}
	}
	var lines []string
	for _, key := range keys {
		value, source, err := store.Get(key)
		if err != nil {
			return "", err
		}
		data, err := json.Marshal(value)
		if err != nil {
			return "", err
		}
		if len(args) > 1 {
			return string(data), nil
		}
		lines = append(lines, fmt.Sprintf("%s = %s (%s)", key, data, source))
	}
	return strings.Join(lines, "\n"), nil
}

// extensionManagementNames returns discovered extension names for /ext
// completion, in the same order and roots as we ext list.
func extensionManagementNames() []string {
	cfg := loadDefaultConfig()
	cfgRes := cfg.ResolveResources()
	seen := map[string]bool{}
	var names []string
	add := func(items []ext.Info) {
		for _, it := range items {
			name := strings.TrimSpace(it.Name)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	add(ext.List(extRootsWithConfig(cfg, "")...))
	paths := append(append([]string(nil), cfgRes.ExtensionPaths...), cfgRes.DeclaredExtensionPaths...)
	for _, p := range paths {
		if items, err := explicitExtensionInfos([]string{p}); err == nil {
			add(items)
		}
	}
	sort.Strings(names)
	return names
}

func extensionSettingsChoices(prior []string) []string {
	if len(prior) == 0 {
		cfg, err := config.Load("")
		if err != nil {
			return nil
		}
		var names []string
		for _, it := range ext.List(filepath.Join(cfg.EffectiveAgentDir(), "ext")) {
			if it.Valid && it.Runtime == "lua" {
				if m, _, err := userSettings(it.Name); err == nil && len(m.Config) > 0 {
					names = append(names, it.Name)
				}
			}
		}
		return names
	}
	m, _, err := userSettings(prior[0])
	if err != nil {
		return nil
	}
	if len(prior) == 1 {
		return append(slices.Sorted(maps.Keys(m.Config)), "--unset")
	}
	if len(prior) != 2 {
		return nil
	}
	if prior[1] == "--unset" || prior[1] == "-unset" {
		return slices.Sorted(maps.Keys(m.Config))
	}
	rule := m.Config[prior[1]]
	if values, ok := rule["enum"].([]any); ok {
		var out []string
		for _, v := range values {
			text := fmt.Sprint(v)
			if strings.ContainsAny(text, "\r\n\t\x1b") {
				continue
			}
			if text == "" || strings.Contains(text, " ") {
				text = fmt.Sprintf("%q", text)
			}
			out = append(out, text)
		}
		return out
	}
	if rule["type"] == "boolean" {
		return []string{"false", "true"}
	}
	return nil
}

// EOF: "ext_settings.go"
