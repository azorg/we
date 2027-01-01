// File: "validate_test.go"

package idxsvc

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestValidateDeclOK checks a valid declaration and its coverage helpers.
func TestValidateDeclOK(t *testing.T) {
	d := testDecl("go-idx", map[string][]string{"go": {"go", "mod"}, "md": {"md"}})
	if err := validateDecl(d); err != nil {
		t.Fatalf("valid decl rejected: %v", err)
	}
	langs, exts := coverageKeys(d)
	if strings.Join(langs, ",") != "go,md" || strings.Join(exts, ",") != "go,mod,md" {
		t.Fatalf("coverage keys = %v %v", langs, exts)
	}
	if !declaresLanguage(d, "go") || declaresLanguage(d, "rust") {
		t.Fatalf("declaresLanguage mismatch")
	}
	if !declaresExtension(d, "mod") || declaresExtension(d, "rs") {
		t.Fatalf("declaresExtension mismatch")
	}
	if !supportsOp(d, "query") || supportsOp(d, "delete") {
		t.Fatalf("supportsOp mismatch")
	}
	if got := languageFor(d, "a/b.MOD"); got != "go" {
		t.Fatalf("languageFor = %q", got)
	}
	if got := languageFor(d, "a/b.unknown"); got != "" {
		t.Fatalf("languageFor unknown = %q", got)
	}
	if got := languageFor(d, "Makefile"); got != "" {
		t.Fatalf("languageFor extensionless = %q", got)
	}
	hyphen := testDecl("cfam-idx", map[string][]string{"c": {"c"}, "c-family": {"h"}})
	if err := validateDecl(hyphen); err != nil {
		t.Fatalf("hyphenated language rejected: %v", err)
	}
}

// TestValidateDeclExtensionTokens checks plus signs without accepting punctuation-only tokens.
func TestValidateDeclExtensionTokens(t *testing.T) {
	for _, tc := range []struct {
		ext   string
		valid bool
	}{
		{"h++", true}, {"c++", true}, {"++", false}, {".++", false}, {"", false},
	} {
		d := testDecl("cfam-idx", map[string][]string{"cpp": {tc.ext}})
		if err := validateDecl(d); (err == nil) != tc.valid {
			t.Errorf("validateDecl extension %q = %v, want valid=%t", tc.ext, err, tc.valid)
		}
	}
}

// TestValidateDeclErrors checks the fail-closed declaration checks.
func TestValidateDeclErrors(t *testing.T) {
	cases := map[string]Decl{
		"bad id":        {ID: "Go", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"contract":      {ID: "go-idx", Contract: 0, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"no languages":  {ID: "go-idx", Contract: 1, Kinds: []string{"function"}, Actions: []string{"query"}},
		"no extensions": {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": nil}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"upper ext":     {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": {"GO"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"dotted ext":    {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": {".go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"dup ext":       {ID: "go-idx", Contract: 1, Languages: map[string][]string{"a": {"x"}, "b": {"x"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"no kinds":      {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Actions: []string{"query"}},
		"bad kind":      {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"Func"}, Actions: []string{"query"}},
		"upper lang":    {ID: "go-idx", Contract: 1, Languages: map[string][]string{"Go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"digit lang":    {ID: "go-idx", Contract: 1, Languages: map[string][]string{"1go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query"}},
		"no actions":    {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}},
		"bad action":    {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"search"}},
		"dup action":    {ID: "go-idx", Contract: 1, Languages: map[string][]string{"go": {"go"}}, Kinds: []string{"function"}, Actions: []string{"query", "query"}},
	}
	for name, decl := range cases {
		if err := validateDecl(decl); err == nil {
			t.Fatalf("%s: invalid declaration accepted", name)
		}
	}
}

// TestValidateRecordPath checks path validation rules.
func TestValidateRecordPath(t *testing.T) {
	good := []string{"a.go", "dir/sub/a.go", "a.go", "docs/README.md"}
	for _, p := range good {
		if err := validateRecordPath(p); err != nil {
			t.Fatalf("path %q rejected: %v", p, err)
		}
	}
	bad := []string{
		"", "/abs.go", "../escape.go", "a/../b.go", "a//b.go", "./a.go", "a/./b.go",
		"a\\b.go", "a\x00b.go", "a\x1fb.go", "c:foo.go", "dir/.env", ".env.local",
		"keys/server.pem", "tls.key", "vault.p12", "cert.pfx", "pass.kdbx",
		"id_rsa", "id_rsa.pub", "credentials", "credentials.json", ".netrc", ".npmrc", ".pypirc",
	}
	for _, p := range bad {
		if err := validateRecordPath(p); err == nil {
			t.Fatalf("path %q accepted", p)
		}
	}
}

// TestSecretFileName checks the secret-like name list.
func TestSecretFileName(t *testing.T) {
	secret := []string{".env", ".env.local", ".ENV", "id_rsa", "id_ed25519.pub", "id_ecdsa",
		"id_dsa", "credentials", "credentials.yml", "credentials-prod.json", "a.pem", "b.KEY",
		"c.p12", "d.pfx", "e.kdbx", ".netrc", ".npmrc", ".pypirc"}
	for _, name := range secret {
		if !secretFileName(name) {
			t.Fatalf("%q not detected as secret", name)
		}
	}
	plain := []string{"", "go.mod", "a.go", "environment.go", "id", "keys.txt", "creds.json"}
	for _, name := range plain {
		if secretFileName(name) {
			t.Fatalf("%q falsely detected as secret", name)
		}
	}
}

// TestRedactText checks the redaction patterns.
func TestRedactText(t *testing.T) {
	if RedactText("") != "" {
		t.Fatalf("empty text changed")
	}
	cases := map[string]string{
		"-----BEGIN RSA PRIVATE KEY-----": "[redacted private key]",
		"sk-1234567890abcdefghij":         "[redacted]",
		"ghp_1234567890abcdefghij1234":    "[redacted]",
		"AKIA1234567890ABCDEF":            "[redacted]",
		"Bearer abcdef12345678":           "Bearer [redacted]",
		"password=hunter2":                "password=[redacted]",
		"api_key: secretvalue":            "api_key: [redacted]",
		"Authorization: basicvalue":       "Authorization: [redacted]",
	}
	for in, want := range cases {
		if got := RedactText(in); got != want {
			t.Fatalf("RedactText(%q) = %q, want %q", in, got, want)
		}
	}
	if got := RedactText("plain identifier"); got != "plain identifier" {
		t.Fatalf("plain text changed: %q", got)
	}
}

// TestClipText checks rune-safe clipping.
func TestClipText(t *testing.T) {
	if got := clipText("abc", 0); got != "abc" {
		t.Fatalf("zero max clipped: %q", got)
	}
	if got := clipText("abcdef", 3); got != "abc" {
		t.Fatalf("clip = %q", got)
	}
	if got := clipText("héllo", 2); got != "h" {
		t.Fatalf("clip must not cut a rune: %q", got)
	}
	if got := clipText("abc", 10); got != "abc" {
		t.Fatalf("short text clipped: %q", got)
	}
}

// TestParseReplyDefaults checks reply defaults and enrichment.
func TestParseReplyDefaults(t *testing.T) {
	decl := goDecl("go-idx")
	rp, err := parseReply(json.RawMessage(`{"status":"complete","records":[{"path":"a.go","start":1,"end":2}]}`), "go-idx", decl, "search", Options{}.withDefaults())
	if err != nil {
		t.Fatalf("parseReply: %v", err)
	}
	if len(rp.items) != 1 || rp.count != 1 {
		t.Fatalf("decoded records = %+v count=%d", rp.items, rp.count)
	}
	rec := rp.items[0]
	if rec.Provider != "go-idx" || rec.Language != "go" || rec.Status != StatusComplete {
		t.Fatalf("record not enriched: %+v", rec)
	}
	missing, err := parseReply(json.RawMessage(`{"records":[{"path":"a.go","start":1}]}`), "go-idx", decl, "search", Options{}.withDefaults())
	if err != nil {
		t.Fatalf("missing status reply: %v", err)
	}
	if missing.Status != StatusError {
		t.Fatalf("missing status must default to error, got %q", missing.Status)
	}
	if missing.items[0].Status != StatusError {
		t.Fatalf("record must inherit error status, got %q", missing.items[0].Status)
	}
	build, err := parseReply(json.RawMessage(`{"status":"complete","files":2,"records":5,"db-bytes":7,"contract-version":1}`), "go-idx", decl, "build", Options{}.withDefaults())
	if err != nil {
		t.Fatalf("build reply: %v", err)
	}
	if build.count != 5 || build.Files != 2 || build.DBBytes != 7 || build.Contract != 1 {
		t.Fatalf("build reply = %+v", build)
	}
	if _, err := parseReply(json.RawMessage(`{"status":"complete","records":-2}`), "go-idx", decl, "build", Options{}.withDefaults()); err == nil {
		t.Fatalf("negative record count accepted")
	}
	if _, err := parseReply(json.RawMessage(`{"status":"complete","records":null}`), "go-idx", decl, "query", Options{}.withDefaults()); err != nil {
		t.Fatalf("null records rejected: %v", err)
	}
}

// TestParseReplyOwnerValidation rejects invalid explicit owner values.
func TestParseReplyOwnerValidation(t *testing.T) {
	decl := goDecl("go-idx")
	opts := Options{MaxRecordBytes: 8}.withDefaults()
	for _, tc := range []struct {
		name, value, want string
	}{
		{"empty", `""`, "owner must be a non-empty string"},
		{"null", `null`, "owner must be a non-empty string"},
		{"number", `17`, "owner must be a non-empty string"},
		{"oversized", `"012345678"`, "owner too long"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := json.RawMessage(`{"status":"complete","records":[{"path":"a.go","owner":` + tc.value + `}]}`)
			if _, err := parseReply(raw, "go-idx", decl, "search", opts); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parseReply error = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestSanitizeRecordRules checks per-record validation rules.
func TestSanitizeRecordRules(t *testing.T) {
	decl := goDecl("go-idx")
	opts := Options{}.withDefaults()
	rec := Record{Path: "a.go", Start: 3, End: 4, Name: "password=x"}
	if err := sanitizeRecord(&rec, "go-idx", decl, StatusComplete, "sym", opts); err != nil {
		t.Fatalf("valid record rejected: %v", err)
	}
	if rec.Name != "password=[redacted]" || rec.Provider != "go-idx" {
		t.Fatalf("record = %+v", rec)
	}
	bad := []Record{
		{Path: "a.go", Start: 0, End: 4},
		{Path: "a.go", Start: 5, End: 4},
		{Path: "a.go", Start: 1, End: -1},
		{Path: "a.go", Start: 1, Status: "weird"},
		{Path: "a.go", Start: 1, Provider: "other"},
		{Path: "a.go", Start: 1, Name: strings.Repeat("x", 5000)},
		{Path: "a.go", Start: 1, Warnings: repeatStrings(65)},
	}
	for _, r := range bad {
		if err := sanitizeRecord(&r, "go-idx", decl, StatusComplete, "sym", opts); err == nil {
			t.Fatalf("invalid record accepted: %+v", r)
		}
	}
	refs := Record{Path: "a.go", Start: 1, End: 2}
	if err := sanitizeRecord(&refs, "go-idx", decl, StatusComplete, "refs", opts); err == nil {
		t.Fatalf("refs record without line accepted")
	}
}

// EOF: "validate_test.go"
