// File: "cycle_test.go"

package cliui

import "testing"

func TestCompletionCycleWrapsAndResets(t *testing.T) {
	items := []string{"dark", "light", "pi"}
	var c CompletionCycle
	got, idx, total, ok := c.Next("l", items, 1)
	if !ok || got != "light" || idx != 1 || total != 1 {
		t.Fatalf("first = %q %d/%d %v", got, idx, total, ok)
	}
	got, idx, total, ok = c.Next("", items, 1)
	if !ok || got != "dark" || idx != 1 || total != 3 {
		t.Fatalf("reset on new prefix = %q %d/%d %v", got, idx, total, ok)
	}
	got, _, _, _ = c.Next("", items, 1)
	if got != "light" {
		t.Fatalf("cycle 2 = %q", got)
	}
	got, _, _, _ = c.Next("", items, 1)
	if got != "pi" {
		t.Fatalf("cycle 3 = %q", got)
	}
	got, _, _, _ = c.Next("", items, 1)
	if got != "dark" {
		t.Fatalf("wrap = %q", got)
	}
	got, _, _, _ = c.Next("", items, -1)
	if got != "pi" {
		t.Fatalf("back wrap = %q", got)
	}
	c.Reset()
	if len(c.matches) != 0 {
		t.Fatalf("reset did not clear matches")
	}
	if _, _, _, ok := c.Next("zzz", items, 1); ok {
		t.Fatalf("unexpected match")
	}
}

// EOF: "cycle_test.go"
