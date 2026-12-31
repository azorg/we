// File: "index_test.go"

package ext

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func validIndexManifest() Manifest {
	return Manifest{
		Name: "idxdemo", Version: "0.1.0", APIVersion: "1", Runtime: "lua", Description: "index demo",
		Permissions: map[string]any{"index": true},
		Provides: map[string]any{"index": map[string]any{
			"id":       "demo-index",
			"contract": 1,
			"languages": map[string]any{
				"go": []any{"go"},
			},
			"kinds":   []any{"func"},
			"actions": []any{"build", "query", "status"},
		}},
	}
}

func TestManifestIndexDeclValidAndAbsent(t *testing.T) {
	m := validIndexManifest()
	decl, present, err := ManifestIndexDecl(m)
	if err != nil || !present {
		t.Fatalf("ManifestIndexDecl = %+v present=%v err=%v", decl, present, err)
	}
	if decl.ID != "demo-index" || decl.Contract != 1 || len(decl.Languages["go"]) != 1 || decl.Languages["go"][0] != "go" ||
		len(decl.Kinds) != 1 || len(decl.Actions) != 3 {
		t.Fatalf("decl = %+v", decl)
	}
	if ds := Validate(m); len(ds) != 0 {
		t.Fatalf("Validate valid index manifest = %+v", ds)
	}
	absent := Manifest{Provides: map[string]any{}}
	if decl, present, err := ManifestIndexDecl(absent); err != nil || present || decl.ID != "" {
		t.Fatalf("absent = %+v present=%v err=%v", decl, present, err)
	}
	if !ValidIndexID("demo-index") || ValidIndexID("Demo") || ValidIndexID("-bad") || ValidIndexID("") {
		t.Fatal("ValidIndexID mismatch")
	}
}

func TestManifestIndexDeclInvalid(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{
			"id":        "demo-index",
			"contract":  1,
			"languages": map[string]any{"go": []any{"go"}},
			"actions":   []any{"query"},
		}
	}
	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
		value  any
	}{
		{"missing id", func(m map[string]any) { delete(m, "id") }, nil},
		{"bad id", func(m map[string]any) { m["id"] = "Bad_ID" }, nil},
		{"contract 2", func(m map[string]any) { m["contract"] = 2 }, nil},
		{"contract fraction", func(m map[string]any) { m["contract"] = 1.5 }, nil},
		{"contract string", func(m map[string]any) { m["contract"] = "1" }, nil},
		{"missing contract", func(m map[string]any) { delete(m, "contract") }, nil},
		{"bad extension", func(m map[string]any) { m["languages"] = map[string]any{"go": []any{"GO"}} }, nil},
		{"dotted extension", func(m map[string]any) { m["languages"] = map[string]any{"go": []any{".go"}} }, nil},
		{"empty language list", func(m map[string]any) { m["languages"] = map[string]any{"go": []any{}} }, nil},
		{"empty languages", func(m map[string]any) { m["languages"] = map[string]any{} }, nil},
		{"bad language name", func(m map[string]any) { m["languages"] = map[string]any{"Go": []any{"go"}} }, nil},
		{"empty actions", func(m map[string]any) { m["actions"] = []any{} }, nil},
		{"missing actions", func(m map[string]any) { delete(m, "actions") }, nil},
		{"unknown action", func(m map[string]any) { m["actions"] = []any{"search"} }, nil},
		{"non-map declaration", nil, "demo-index"},
		{"list declaration", nil, []any{base()}},
	} {
		entry := base()
		if tc.mutate != nil {
			tc.mutate(entry)
		}
		var value any = entry
		if tc.value != nil {
			value = tc.value
		}
		m := Manifest{Provides: map[string]any{"index": value}}
		decl, present, err := ManifestIndexDecl(m)
		if err == nil || !present || decl.ID != "" {
			t.Errorf("%s: ManifestIndexDecl = %+v present=%v err=%v, want error", tc.name, decl, present, err)
		}
	}
}

func TestValidateIndexPermissions(t *testing.T) {
	m := validIndexManifest()
	delete(m.Permissions, "index")
	ds := Validate(m)
	found := false
	for _, d := range ds {
		if d.Field == "permissions.index" && d.Message == `index provider requires "permissions.index: true"` {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing permissions.index diagnostic: %+v", ds)
	}

	m = validIndexManifest()
	m.Permissions["index"] = "yes"
	ds = Validate(m)
	boolDiag := false
	for _, d := range ds {
		if d.Field == "permissions.index" && d.Message == "expected boolean" {
			boolDiag = true
		}
	}
	if !boolDiag {
		t.Fatalf("non-bool permissions.index accepted: %+v", ds)
	}

	m = validIndexManifest()
	m.Provides["index"] = map[string]any{"id": "demo-index", "contract": 2, "languages": map[string]any{"go": []any{"go"}}, "actions": []any{"query"}}
	fieldDiag := false
	for _, d := range Validate(m) {
		if d.Field == "provides.index" {
			fieldDiag = true
		}
	}
	if !fieldDiag {
		t.Fatal("invalid provides.index validation missing")
	}
}

func startIndexLua(t *testing.T, script string, perms map[string]any) (*LuaRuntime, error) {
	t.Helper()
	dir, m := makeLuaExt(t, script)
	m.Permissions = perms
	return StartLua(dir, m, LuaOptions{Timeout: time.Second, IndexGrant: func() bool { return true }})
}

func TestLuaIndexRegisterAndInvoke(t *testing.T) {
	script := `
we.index.register({
  id = "demo-index",
  contract = 1,
  build = function(args) return {status = "complete", built = true} end,
  query = function(args)
    return {
      status = "complete",
      records = {
        {path = "a.go", start = 1, ["end"] = 2, line = 1, kind = "func", name = tostring(args.query or ""), language = "go", provider = "demo-index"},
      },
    }
  end,
  status = function(args) return {status = "complete"} end,
})
`
	rt, err := startIndexLua(t, script, map[string]any{"index": true})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	id, contract, actions := rt.IndexRegistration()
	if id != "demo-index" || contract != 1 || strings.Join(actions, ",") != "build,query,status" {
		t.Fatalf("IndexRegistration = %q %d %v", id, contract, actions)
	}
	raw, err := rt.Invoke(context.Background(), "index:query", map[string]any{"action": "search", "query": "Probe", "limit": 10})
	if err != nil {
		t.Fatalf("index:query err=%v", err)
	}
	var out struct {
		Status  string `json:"status"`
		Records []struct {
			Path string `json:"path"`
			Name string `json:"name"`
		} `json:"records"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("result %s: %v", raw, err)
	}
	if out.Status != "complete" || len(out.Records) != 1 || out.Records[0].Path != "a.go" || out.Records[0].Name != "Probe" {
		t.Fatalf("index:query result = %s", raw)
	}
	if _, err := rt.Invoke(context.Background(), "index:status", map[string]any{}); err != nil {
		t.Fatalf("index:status err=%v", err)
	}
	if _, err := rt.Invoke(context.Background(), "index:build", map[string]any{}); err != nil {
		t.Fatalf("index:build err=%v", err)
	}
	if _, err := rt.Invoke(context.Background(), "index:reset", map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), `lua: index operation "reset" is not registered`) {
		t.Fatalf("unknown op err=%v", err)
	}
	rt.man.Permissions["index"] = false
	if _, err := rt.Invoke(context.Background(), "index:query", map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "permission index is required") {
		t.Fatalf("revoked permission err=%v", err)
	}
}

func TestLuaIndexRegisterErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		perms  map[string]any
		want   string
	}{
		{
			name:   "no permission",
			script: `we.index.register({id = "demo-index", query = function() end})`,
			perms:  map[string]any{},
			want:   "permission index is required",
		},
		{
			name:   "invalid id",
			script: `we.index.register({id = "Bad_ID", query = function() end})`,
			perms:  map[string]any{"index": true},
			want:   "invalid provider id",
		},
		{
			name:   "missing handlers",
			script: `we.index.register({id = "demo-index"})`,
			perms:  map[string]any{"index": true},
			want:   "at least one of build, query, status handler is required",
		},
		{
			name:   "non-function handler",
			script: `we.index.register({id = "demo-index", query = "nope"})`,
			perms:  map[string]any{"index": true},
			want:   "must be a function",
		},
		{
			name:   "bad contract",
			script: `we.index.register({id = "demo-index", contract = 2, query = function() end})`,
			perms:  map[string]any{"index": true},
			want:   "contract must be 1",
		},
		{
			name: "duplicate registration",
			script: `we.index.register({id = "demo-index", query = function() end})
we.index.register({id = "demo-index", query = function() end})`,
			perms: map[string]any{"index": true},
			want:  "already registered",
		},
	} {
		rt, err := startIndexLua(t, tc.script, tc.perms)
		if err == nil {
			rt.Close()
			t.Errorf("%s: StartLua succeeded, want error containing %q", tc.name, tc.want)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err=%v, want contains %q", tc.name, err, tc.want)
		}
	}
}

func TestLuaIndexResetDropsRegistration(t *testing.T) {
	script := `
registerTool({name = "setup_index", description = "register index", schema = {type = "object"}, handler = function(args)
  we.index.register({id = "demo-index", query = function(args) return {status = "complete"} end})
  return {ok = true}
end})
`
	rt, err := startIndexLua(t, script, map[string]any{"index": true})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if id, _, actions := rt.IndexRegistration(); id != "" || len(actions) != 0 {
		t.Fatalf("pre-registration = %q %v", id, actions)
	}
	if _, err := rt.Invoke(context.Background(), "index:query", map[string]any{}); err == nil {
		t.Fatal("index:query before registration succeeded")
	}
	if _, err := rt.Invoke(context.Background(), "setup_index", map[string]any{}); err != nil {
		t.Fatalf("setup_index err=%v", err)
	}
	if id, contract, _ := rt.IndexRegistration(); id != "demo-index" || contract != 1 {
		t.Fatalf("registration = %q %d", id, contract)
	}
	if _, err := rt.Invoke(context.Background(), "index:query", map[string]any{}); err != nil {
		t.Fatalf("index:query after registration err=%v", err)
	}
	if err := rt.Reload(context.Background()); err != nil {
		t.Fatalf("Reload err=%v", err)
	}
	if id, _, _ := rt.IndexRegistration(); id != "" {
		t.Fatalf("registration survived reset: %q", id)
	}
	if _, err := rt.Invoke(context.Background(), "index:query", map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), `lua: index operation "query" is not registered`) {
		t.Fatalf("index:query after reset err=%v", err)
	}
}

// EOF: "index_test.go"
