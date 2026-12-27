// File: "index_windows_test.go"

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/idx"
)

func TestWindowsIndexRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WEIDX_CACHE", filepath.Join(dir, "Кэш индекса"))
	root := filepath.Join(dir, "Мой проект")
	if err := os.MkdirAll(filepath.Join(root, "пример"), 0o700); err != nil {
		t.Fatal(err)
	}
	const source = "пример/привет.go"
	const guide = "пример/Первый шаг.md"
	for name, text := range map[string]string{
		"go.mod": "module example.org/demo\r\n",
		source:   "package demo\r\n\r\nfunc Привет() string {\r\n\treturn \"Мир\"\r\n}\r\n",
		guide:    "# Начало работы\r\n\r\nОписание проекта.\r\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	built, err := idx.Build(root)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := idx.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Root != root || !loaded.Built.Equal(built.Built) {
		t.Fatalf("unexpected cached index: root %q, built %v", loaded.Root, loaded.Built)
	}
	hits := idx.Sym(loaded, "Привет", idx.DefaultLimit)
	if len(hits) != 1 || hits[0].Path != source || hits[0].Start != 3 || hits[0].End != 5 {
		t.Errorf("unexpected symbol hits: %+v", hits)
	}
	docs := idx.Docs(loaded, "Начало", idx.DefaultLimit)
	if len(docs) != 1 || docs[0].Path != guide || docs[0].Title != "Начало работы" {
		t.Errorf("unexpected document hits: %+v", docs)
	}

	// Change the size as well as the content, even on coarse timestamp filesystems.
	updated := "package demo\r\n\r\nfunc Обновлено() {}\r\n"
	if err := os.WriteFile(filepath.Join(root, source), []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	refreshed, err := idx.LoadFresh(root)
	if err != nil {
		t.Fatal(err)
	}
	if hits := idx.Sym(refreshed, "Обновлено", idx.DefaultLimit); len(hits) != 1 || hits[0].Path != source {
		t.Errorf("unexpected live symbol hits: %+v", hits)
	}
	fresh, err := idx.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if old := idx.Sym(fresh, "Привет", idx.DefaultLimit); len(old) != 0 {
		t.Errorf("stale symbol after refresh: %+v", old)
	}
	hits = idx.Sym(fresh, "Обновлено", idx.DefaultLimit)
	if len(hits) != 1 || hits[0].Path != source || hits[0].Start != 3 {
		t.Errorf("unexpected refreshed symbol hits: %+v", hits)
	}
}

// EOF: "index_windows_test.go"
