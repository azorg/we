// File: "main_test.go"

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureSource = `package ext

func setup(L *lua.LState, weTable *lua.LTable) {
	setLuaFields(weTable, map[string]lua.LValue{
		"log": L.NewFunction(nil),
	})
	L.SetGlobal("json", nil)
	sessionState.RawSetString("get", L.NewFunction(nil))
}
`

const fixtureEvents = `package core

const EventSettled EventType = "agent_settled"
`

const fixtureSkill = `# Lua extension skill

Нормы: SPEC-D §5.2, §5.6, §5.9; REQ-EXT-071.
События: agent_settled, agent_end; schema properties; storage: true; utf8_cut.

<!-- lua-api:begin -->
` + "`json` `we.log` `we.session.state` `we.session.state.get`" + `
<!-- lua-api:end -->

<!-- lua-events:begin -->
` + "`agent_settled`" + `
<!-- lua-events:end -->
`

// writeSkillFixture writes a minimal repository with the skill and sources.
func writeSkillFixture(t *testing.T, source, events, skill string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"pkg/ext/lua.go":          source,
		"internal/core/events.go": events,
		skillRelativePath:         skill,
	}
	for rel, body := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestCheckPasses verifies a matching skill inventory is accepted.
func TestCheckPasses(t *testing.T) {
	root := writeSkillFixture(t, fixtureSource, fixtureEvents, fixtureSkill)
	problems, err := check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
}

// TestCheckDetectsAPIDrift verifies a new or removed API symbol fails the gate.
func TestCheckDetectsAPIDrift(t *testing.T) {
	root := writeSkillFixture(t, fixtureSource, fixtureEvents, fixtureSkill)
	path := filepath.Join(root, "pkg/ext/lua.go")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	added := string(source) + "\nfunc extra(L *lua.LState) { L.SetGlobal(\"newApi\", nil) }\n"
	if err := os.WriteFile(path, []byte(added), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(problems, "\n"), "newApi") {
		t.Fatalf("expected newApi drift, got %v", problems)
	}
	// Updating the skill inventory resolves the drift.
	skillPath := filepath.Join(root, skillRelativePath)
	updated := strings.Replace(fixtureSkill, "`we.session.state.get`", "`newApi` `we.session.state.get`", 1)
	if err := os.WriteFile(skillPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	if problems, err = check(root); err != nil || len(problems) != 0 {
		t.Fatalf("updated skill: problems=%v err=%v", problems, err)
	}
	// Removing a symbol from source makes the old skill entry unknown.
	removed := strings.Replace(added, `L.SetGlobal("newApi", nil)`, "", 1)
	if err := os.WriteFile(path, []byte(removed), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err = check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(problems, "\n"), "unknown in source") {
		t.Fatalf("expected removed-symbol drift, got %v", problems)
	}
}

// TestCheckDetectsStructuralDrift verifies missing markers and anchors fail.
func TestCheckDetectsStructuralDrift(t *testing.T) {
	for name, skill := range map[string]string{
		"missing api marker":   strings.Replace(fixtureSkill, apiBegin, "", 1),
		"missing event marker": strings.Replace(fixtureSkill, eventsEnd, "", 1),
		"empty api block": strings.Replace(fixtureSkill,
			"`json` `we.log` `we.session.state` `we.session.state.get`", "", 1),
		"missing anchor": strings.Replace(fixtureSkill, "REQ-EXT-071", "", 1),
		"missing event":  strings.Replace(fixtureSkill, "`agent_settled`", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			root := writeSkillFixture(t, fixtureSource, fixtureEvents, skill)
			problems, err := check(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) == 0 {
				t.Fatal("expected drift findings")
			}
		})
	}
}

// TestRunSuccess verifies the command-line success path and output.
func TestRunSuccess(t *testing.T) {
	root := writeSkillFixture(t, fixtureSource, fixtureEvents, fixtureSkill)
	var out, errOut bytes.Buffer
	if code := run([]string{"-root", root}, &out, &errOut); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "lua-skill-check: ok (4 Lua symbols, 1 events)") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
}

type failedOutput struct{}

func (failedOutput) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestRunOutputFailure(t *testing.T) {
	root := writeSkillFixture(t, fixtureSource, fixtureEvents, fixtureSkill)
	var errOut bytes.Buffer
	if code := run([]string{"-root", root}, failedOutput{}, &errOut); code != 2 {
		t.Fatalf("code=%d, want 2 on output failure", code)
	}
	if !strings.Contains(errOut.String(), io.ErrClosedPipe.Error()) {
		t.Fatalf("missing output error: %q", errOut.String())
	}
	drift := writeSkillFixture(t, fixtureSource, fixtureEvents,
		strings.Replace(fixtureSkill, "REQ-EXT-071", "", 1))
	if code := run([]string{"-root", drift}, io.Discard, failedOutput{}); code != 2 {
		t.Fatalf("code=%d, want 2 on diagnostic failure", code)
	}
}

// TestRunFindings verifies the command-line failure path on drift.
func TestRunFindings(t *testing.T) {
	root := writeSkillFixture(t, fixtureSource, fixtureEvents,
		strings.Replace(fixtureSkill, "REQ-EXT-071", "", 1))
	var out, errOut bytes.Buffer
	if code := run([]string{"-root", root}, &out, &errOut); code != 1 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "FAIL") || !strings.Contains(errOut.String(), "REQ-EXT-071") {
		t.Fatalf("unexpected stderr: %q", errOut.String())
	}
}

// TestRunErrors verifies missing files and invalid flags return code 2.
func TestRunErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-root", t.TempDir()}, &out, &errOut); code != 2 {
		t.Fatalf("missing skill code=%d stderr=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"-unknown"}, &out, &errOut); code != 2 {
		t.Fatalf("invalid flag code=%d stderr=%q", code, errOut.String())
	}
}

// TestCheckRepository verifies the real skill matches the repository API.
func TestCheckRepository(t *testing.T) {
	problems, err := check(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("repository skill drift: %v", problems)
	}
}

// EOF: "main_test.go"
