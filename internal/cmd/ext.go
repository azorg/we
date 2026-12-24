// File: "ext.go"

package cmd

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/ext"
)

type extApp struct{}

func (extApp) Name() string { return "ext" }
func (extApp) Description() string {
	return "scaffold, lint and list extensions (prompt/skill/lua/go/python/mcp)"
}

func extRootsWithConfig(cfg config.Config, extra string) []string {
	var roots []string
	if strings.TrimSpace(extra) != "" {
		roots = append(roots, extra)
		return roots
	}
	res := cfg.ResolveResources()
	roots = append(roots, res.ExtensionDir)
	roots = append(roots, res.ExtensionRoots...)
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, filepath.Join(wd, ".we", "ext"))
	}
	return roots
}

func (extApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "ext", args); handled {
		return code
	}
	if len(args) == 0 {
		outWriteln(streams.Stderr, "usage: we ext <new|lint|list|test> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "config":
		out, err := extensionSettings(args[1:])
		if err != nil {
			outWriteln(streams.Stderr, "we ext config:", err)
			return 1
		}
		outWriteln(streams.Stdout, out)
		return 0
	case "new":
		return runExtNew(streams, args[1:])
	case "lint":
		return runExtLint(streams, args[1:])
	case "list", "ls":
		return runExtList(streams, args[1:])
	case "test":
		return runExtLint(streams, append([]string{"--test"}, args[1:]...))
	case "invoke":
		return runExtInvoke(streams, args[1:])
	case "pack", "export":
		return runExtPack(streams, sub, args[1:])
	case "install", "import":
		return runExtInstall(streams, sub, args[1:])
	case "enable", "disable":
		return runExtToggle(streams, sub, args[1:])
	case "uninstall":
		return runExtUninstall(streams, args[1:])
	case "keygen":
		return runExtKeygen(streams, args[1:])
	default:
		outWritef(streams.Stderr, "we ext: unknown subcommand %q\n", sub)
		return 2
	}
}

func runExtNew(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext new", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var runtime, dir string
	fs.StringVar(&runtime, "runtime", "prompt", "runtime: prompt|skill|lua|go|python|mcp")
	fs.StringVar(&dir, "dir", "", "extensions root directory (default ~/.we/ext)")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext new: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWriteln(streams.Stderr, "we ext new: extension name is required")
		return 2
	}
	base := dir
	if base == "" {
		base = loadDefaultConfig().EffectiveExtensionDir()
	}
	path, err := ext.New(base, rest[0], runtime)
	if err != nil {
		outWritef(streams.Stderr, "we ext new: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "extension created: %s\n", path)
	return 0
}

func runExtLint(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext lint", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON, test bool
	fs.BoolVar(&asJSON, "json", false, "print JSON diagnostics")
	fs.BoolVar(&test, "test", false, "also run basic entry checks (smoke)")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext lint: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWriteln(streams.Stderr, "we ext lint: path is required")
		return 2
	}
	dir := rest[0]
	m, ds, err := ext.Lint(dir)
	if err != nil {
		// Standalone skills (SKILL.md dirs/files) are validated with the
		// skill validator when no extension manifest is present.
		if sk, sds, serr := ext.ValidateSkill(dir); serr == nil {
			ok := len(sds) == 0
			if asJSON {
				payload := map[string]any{"ok": ok, "kind": "skill", "path": sk.Path, "name": sk.Name, "diagnostics": sds}
				code := writeJSON(streams, payload)
				if code != 0 {
					return code
				}
				if !ok {
					return 1
				}
				return 0
			}
			if ok {
				outWritef(streams.Stdout, "skill ok: %s (%s)\n", sk.Name, sk.Path)
				return 0
			}
			for _, d := range sds {
				if d.Field != "" {
					outWritef(streams.Stderr, "%s: %s\n", d.Field, d.Message)
				} else {
					outWriteln(streams.Stderr, d.Message)
				}
			}
			return 1
		}
		if asJSON {
			return writeJSON(streams, map[string]any{"ok": false, "path": dir, "error": err.Error()})
		}
		outWritef(streams.Stderr, "we ext lint: %v\n", err)
		return 1
	}
	// Basic smoke checks: entry must be readable/non-empty.
	if test && len(ds) == 0 && strings.TrimSpace(m.Entry) != "" {
		entry := filepath.Join(dir, filepath.FromSlash(m.Entry))
		if info, err := os.Stat(entry); err == nil && info.Size() == 0 {
			ds = append(ds, ext.Diagnostic{Field: "entry", Message: "entry file is empty"})
		} else {
			m.Permissions = config.ApplyDefaultPermissions(m.Permissions, loadDefaultConfig().ResolveResources().DefaultPermissions)
			switch strings.ToLower(strings.TrimSpace(m.Runtime)) {
			case "lua":
				rt, lerr := ext.StartLua(dir, m, ext.LuaOptions{Timeout: DefaultLuaTimeout})
				if lerr != nil {
					ds = append(ds, ext.Diagnostic{Field: "runtime", Message: lerr.Error()})
				} else {
					ctx, cancel := context.WithTimeout(context.Background(), DefaultLuaTimeout)
					_, rerr := rt.Register(ctx)
					cancel()
					if rerr != nil {
						ds = append(ds, ext.Diagnostic{Field: "runtime", Message: rerr.Error()})
					}
					rt.Close()
				}
			case "python", "go":
				testManifest := m
				var tempBin string
				if strings.EqualFold(m.Runtime, "go") && strings.HasSuffix(strings.ToLower(m.Entry), ".go") {
					tempBin = filepath.Join(dir, ".we-test-bin")
					// #nosec G204 -- go build runs on the validated extension entry with fixed arguments
					cmd := exec.CommandContext(context.Background(), "go", "build", "-o", tempBin, filepath.FromSlash(m.Entry))
					cmd.Dir = dir
					cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
					if out, berr := cmd.CombinedOutput(); berr != nil {
						msg := strings.TrimSpace(string(out))
						if len(msg) > DefaultExtBuildOutputLimit {
							msg = msg[len(msg)-DefaultExtBuildOutputLimit:]
						}
						ds = append(ds, ext.Diagnostic{Field: "runtime", Message: "go build failed: " + berr.Error() + ": " + msg})
						break
					}
					// #nosec G302 -- temporary extension binary must be executable for the runtime test
					_ = os.Chmod(tempBin, DefaultGeneratedExtBinaryPerm)
					testManifest.Entry = ".we-test-bin"
				}
				defer func() {
					if tempBin != "" {
						_ = os.Remove(tempBin)
					}
				}()
				rc, rerr := ext.StartRuntime(dir, testManifest)
				if rerr != nil {
					ds = append(ds, ext.Diagnostic{Field: "runtime", Message: rerr.Error()})
				} else {
					ctx, cancel := context.WithTimeout(context.Background(), DefaultRuntimeProbeTimeout)
					_, ierr := rc.Initialize(ctx)
					if ierr == nil {
						_, ierr = rc.Register(ctx)
					}
					cancel()
					if ierr != nil {
						ds = append(ds, ext.Diagnostic{Field: "runtime", Message: ierr.Error()})
					}
					_ = rc.Close()
				}
			}
		}
	}
	ok := len(ds) == 0
	if asJSON {
		payload := map[string]any{"ok": ok, "path": dir, "name": m.Name, "version": m.Version, "runtime": m.Runtime, "diagnostics": ds}
		code := writeJSON(streams, payload)
		if code != 0 {
			return code
		}
		if !ok {
			return 1
		}
		return 0
	}
	if ok {
		outWritef(streams.Stdout, "ext ok: %s %s (%s)\n", m.Name, m.Version, m.Runtime)
		return 0
	}
	for _, d := range ds {
		if d.Field != "" {
			outWritef(streams.Stderr, "%s: %s\n", d.Field, d.Message)
		} else {
			outWriteln(streams.Stderr, d.Message)
		}
	}
	return 1
}

func runExtInvoke(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext invoke", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var timeout time.Duration
	fs.DurationVar(&timeout, "timeout", DefaultExtensionTimeout, "invoke timeout")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext invoke: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) < 2 {
		outWriteln(streams.Stderr, "we ext invoke: usage: we ext invoke <path> <tool> [json-args]")
		return 2
	}
	dir, toolName := rest[0], rest[1]
	rawArgs := "{}"
	if len(rest) > 2 {
		rawArgs = strings.Join(rest[2:], " ")
	}
	argsMap := map[string]any{}
	if err := json.Unmarshal([]byte(rawArgs), &argsMap); err != nil {
		outWritef(streams.Stderr, "we ext invoke: invalid json arguments: %v\n", err)
		return 2
	}
	m, ds, err := ext.Lint(dir)
	if err != nil {
		outWritef(streams.Stderr, "we ext invoke: %v\n", err)
		return 1
	}
	if len(ds) > 0 {
		outWritef(streams.Stderr, "we ext invoke: %s: %s\n", ds[0].Field, ds[0].Message)
		return 1
	}
	m.Permissions = config.ApplyDefaultPermissions(m.Permissions, loadDefaultConfig().ResolveResources().DefaultPermissions)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	runtimeName := strings.ToLower(strings.TrimSpace(m.Runtime))
	var raw json.RawMessage
	switch runtimeName {
	case "lua":
		rt, err := ext.StartLua(dir, m, ext.LuaOptions{Timeout: timeout})
		if err != nil {
			outWritef(streams.Stderr, "we ext invoke: %v\n", err)
			return 1
		}
		defer rt.Close()
		reg, err := rt.Register(ctx)
		if err != nil {
			outWritef(streams.Stderr, "we ext invoke: register: %v\n", err)
			return 1
		}
		if !hasExtTool(parseExtTools(reg.Tools), toolName) {
			outWritef(streams.Stderr, "we ext invoke: unknown tool %q (not advertised by register)\n", toolName)
			return 1
		}
		raw, err = rt.Invoke(ctx, toolName, argsMap)
		if err != nil {
			outWritef(streams.Stderr, "we ext invoke: %v\n", err)
			return 1
		}
	case "go", "python":
		rt, err := ext.StartRuntime(dir, m)
		if err != nil {
			outWritef(streams.Stderr, "we ext invoke: %v\n", err)
			return 1
		}
		defer func() { _ = rt.Close() }()
		if _, err := rt.Initialize(ctx); err != nil {
			outWritef(streams.Stderr, "we ext invoke: initialize: %v\n", err)
			return 1
		}
		reg, err := rt.Register(ctx)
		if err != nil {
			outWritef(streams.Stderr, "we ext invoke: register: %v\n", err)
			return 1
		}
		if !hasExtTool(parseExtTools(reg.Tools), toolName) {
			outWritef(streams.Stderr, "we ext invoke: unknown tool %q (not advertised by register)\n", toolName)
			return 1
		}
		raw, err = rt.Invoke(ctx, toolName, argsMap)
		if err != nil {
			outWritef(streams.Stderr, "we ext invoke: %v\n", err)
			return 1
		}
	default:
		outWritef(streams.Stderr, "we ext invoke: runtime %q does not expose tools (use lint/test or MCP probe)\n", m.Runtime)
		return 2
	}
	if len(raw) == 0 {
		outWriteln(streams.Stdout, "{}")
		return 0
	}
	outWriteln(streams.Stdout, string(raw))
	return 0
}

func hasExtTool(tools []extLuaTool, name string) bool {
	for _, t := range tools {
		if t.Name == name {
			return true
		}
	}
	return false
}

func runExtList(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir string
	var asJSON bool
	fs.StringVar(&dir, "dir", "", "extensions root directory")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext list: %v\n", err)
		return 2
	}
	cfg := loadDefaultConfig()
	cfgRes := cfg.ResolveResources()
	items := ext.List(extRootsWithConfig(cfg, dir)...)
	seenInfo := map[string]bool{}
	for _, it := range items {
		seenInfo[it.Path] = true
	}
	var warnings []string
	warnings = append(warnings, cfgRes.Warnings...)
	configPaths := append(append([]string(nil), cfgRes.ExtensionPaths...), cfgRes.DeclaredExtensionPaths...)
	for _, p := range configPaths {
		infos, perr := explicitExtensionInfos([]string{p})
		if perr != nil {
			warnings = append(warnings, fmt.Sprintf("extension path %q skipped: %v", p, perr))
			continue
		}
		for _, it := range infos {
			if !seenInfo[it.Path] {
				seenInfo[it.Path] = true
				items = append(items, it)
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	printWarnings(streams, "we ext list", warnings)
	if asJSON {
		return writeJSON(streams, items)
	}
	if len(items) == 0 {
		outWriteln(streams.Stdout, "no extensions found")
		return 0
	}
	for _, it := range items {
		status := "ok"
		if !it.Valid {
			status = "invalid: " + it.ErrorText
		}
		if !ext.ExtensionEnabled(cfgRes.AgentDir, it.Name, cfgRes.Enabled, cfgRes.Disabled) {
			status = "disabled"
		}
		outWritef(streams.Stdout, "%s\t%s\t%s\t%s\t%s\n", it.Name, it.Version, it.Runtime, status, it.Path)
	}
	return 0
}

func defaultSigningKeyPath() string {
	return filepath.Join(loadDefaultConfig().EffectiveAgentDir(), "keys", "we-signing.key")
}

func publicKeyForPrivate(keyPath string) string {
	if strings.HasSuffix(keyPath, ".key") {
		return strings.TrimSuffix(keyPath, ".key") + ".pub"
	}
	return keyPath + ".pub"
}

// ensureSigningKey returns keyPath, generating an Ed25519 key pair when the
// key is absent (zero-config) and informing the user where the keys are.
func ensureSigningKey(streams IO, keyPath string) (string, error) {
	if strings.TrimSpace(keyPath) == "" {
		keyPath = defaultSigningKeyPath()
	}
	if _, err := os.Stat(keyPath); err == nil {
		return keyPath, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), DefaultSigningKeyDirPerm); err != nil && filepath.Dir(keyPath) != "." {
		return "", err
	}
	priv, pub, fp, err := ext.GenerateSigningKey()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(keyPath, priv, DefaultSigningKeyFilePerm); err != nil {
		return "", err
	}
	pubPath := publicKeyForPrivate(keyPath)
	// #nosec G306 -- extension signing public key is public material (0644)
	if err := os.WriteFile(pubPath, pub, DefaultSigningPubFilePerm); err != nil {
		return "", err
	}
	outWritef(streams.Stderr, "we: generated signing key %s (0600) and public key %s (0644); fingerprint: %s\n", keyPath, pubPath, fp)
	outWritef(streams.Stderr, "we: copy %s into ~/.we/trusted-keys/ to verify packages signed by this key\n", pubPath)
	return keyPath, nil
}

func runExtPack(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("ext "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var out, signKey string
	var sign bool
	fs.StringVar(&out, "out", "", "output .we-pack path")
	fs.BoolVar(&sign, "sign", false, "sign with the default signing key (auto-generates the key pair when missing)")
	fs.StringVar(&signKey, "sign-key", "", "Ed25519 private key PEM for detached MANIFEST.sig (auto-generated when missing)")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWritef(streams.Stderr, "we ext %s: path is required\n", sub)
		return 2
	}
	if out == "" && len(rest) > 1 {
		out = rest[1]
	}
	if sign && signKey == "" {
		signKey = defaultSigningKeyPath()
	}
	if signKey != "" {
		var err error
		signKey, err = ensureSigningKey(streams, signKey)
		if err != nil {
			outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
			return 1
		}
	}
	path, m, err := ext.PackSigned(rest[0], out, signKey)
	if err != nil {
		outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 1
	}
	magic, meta, ierr := ext.InspectPack(path, "")
	outWritef(streams.Stdout, "extension packed: %s (%s %s)\n", path, m.Name, m.Version)
	if ierr != nil {
		outWritef(streams.Stderr, "we ext %s: inspect: %v\n", sub, ierr)
		return 1
	}
	outWritef(streams.Stdout, "review-hash: sha256:%s\n", meta.ReviewHash)
	if meta.Signed {
		outWritef(streams.Stdout, "signature: %s signer=%s\n", meta.SignatureStatus, meta.SignerFingerprint)
	} else {
		outWriteln(streams.Stdout, "signature: none")
	}
	_ = magic
	return 0
}

func runExtInstall(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("ext "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir, trustedKeysDir, reviewToken string
	var yes, overwrite bool
	fs.StringVar(&dir, "dir", "", "destination extensions root (default ~/.we/ext)")
	fs.BoolVar(&yes, "yes", false, "confirm install after reviewing hash/permissions/signature")
	fs.BoolVar(&overwrite, "overwrite", false, "overwrite an existing extension")
	fs.StringVar(&trustedKeysDir, "trusted-keys", "", "directory with trusted Ed25519 .pub keys (default ~/.we/trusted-keys)")
	fs.StringVar(&reviewToken, "review-token", "", "expected review hash (sha256:<hex> or <hex>)")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWritef(streams.Stderr, "we ext %s: .we-pack path is required\n", sub)
		return 2
	}
	cfg := loadDefaultConfig()
	root := dir
	if root == "" {
		root = cfg.EffectiveExtensionDir()
	}
	if trustedKeysDir == "" {
		trustedKeysDir = filepath.Join(cfg.EffectiveAgentDir(), "trusted-keys")
	}
	m, meta, err := ext.InspectPack(rest[0], trustedKeysDir)
	if err != nil {
		outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 1
	}
	outWritef(streams.Stdout, "package: %s %s (%s)\n", m.Name, m.Version, m.Runtime)
	outWritef(streams.Stdout, "review-hash: sha256:%s\n", meta.ReviewHash)
	if meta.Signed {
		outWritef(streams.Stdout, "signature: %s signer=%s\n", meta.SignatureStatus, meta.SignerFingerprint)
	} else {
		outWriteln(streams.Stdout, "signature: none")
	}
	if len(m.Permissions) > 0 {
		keys := make([]string, 0, len(m.Permissions))
		for k := range m.Permissions {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		outWritef(streams.Stdout, "permissions declared: %d (%s)\n", len(m.Permissions), strings.Join(keys, ", "))
	} else {
		outWriteln(streams.Stdout, "permissions: none declared (deny-by-default)")
	}
	if strings.TrimSpace(reviewToken) != "" {
		want := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(reviewToken)), "sha256:")
		if want != strings.ToLower(meta.ReviewHash) {
			outWriteln(streams.Stderr, "we ext install: review token does not match package review hash")
			return 2
		}
	}
	if meta.Signed && meta.SignatureStatus != "verified" {
		outWriteln(streams.Stderr, "we ext install: warning: signing key is not in trusted-keys; explicit --yes required")
	}
	// Review first without extracting? Install requires --yes after review.
	if !yes {
		outWritef(streams.Stderr, "we ext %s: review the package and pass --yes to install (no code is executed on install)\n", sub)
		return 2
	}
	info, installed, installedMeta, err := ext.InstallWithOptions(rest[0], root, ext.InstallOptions{Overwrite: overwrite, TrustedKeysDir: trustedKeysDir})
	if err != nil {
		outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 1
	}
	outWritef(streams.Stdout, "extension installed: %s %s (%s) -> %s\n", info.Name, info.Version, info.Runtime, info.Path)
	outWritef(streams.Stdout, "review-hash: sha256:%s signature:%s\n", installedMeta.ReviewHash, installedMeta.SignatureStatus)
	if len(installed.Permissions) > 0 {
		outWritef(streams.Stdout, "permissions declared: %d (review manifest)\n", len(installed.Permissions))
	} else {
		outWriteln(streams.Stdout, "permissions: none declared (deny-by-default)")
	}
	return 0
}

func runExtKeygen(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext keygen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var out string
	fs.StringVar(&out, "out", filepath.Join(loadDefaultConfig().EffectiveAgentDir(), "keys", "we-signing"), "output key prefix (creates <out>.key and <out>.pub)")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext keygen: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 0 {
		out = fs.Args()[0]
	}
	priv, pub, fp, err := ext.GenerateSigningKey()
	if err != nil {
		outWritef(streams.Stderr, "we ext keygen: %v\n", err)
		return 1
	}
	// #nosec G301 -- extension key directory mode is intentional for extension tooling
	if err := os.MkdirAll(filepath.Dir(out), DefaultGeneratedExtBinaryPerm); err != nil && filepath.Dir(out) != "." {
		outWritef(streams.Stderr, "we ext keygen: %v\n", err)
		return 1
	}
	if err := os.WriteFile(out+".key", priv, DefaultSigningKeyFilePerm); err != nil {
		outWritef(streams.Stderr, "we ext keygen: %v\n", err)
		return 1
	}
	// #nosec G306 -- extension signing public key is public material (0644)
	if err := os.WriteFile(out+".pub", pub, DefaultSigningPubFilePerm); err != nil {
		outWritef(streams.Stderr, "we ext keygen: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "signing key: %s.key (0600)\npublic key: %s.pub\nfingerprint: %s\n", out, out, fp)
	return 0
}

func runExtToggle(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("ext "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWritef(streams.Stderr, "we ext %s: extension name is required\n", sub)
		return 2
	}
	name := strings.TrimSpace(rest[0])
	enable := sub == "enable"
	if err := ext.SetEnabled(loadDefaultConfig().EffectiveAgentDir(), name, enable); err != nil {
		outWritef(streams.Stderr, "we ext %s: %v\n", sub, err)
		return 1
	}
	if enable {
		outWritef(streams.Stdout, "extension enabled: %s\n", name)
	} else {
		outWritef(streams.Stdout, "extension disabled: %s\n", name)
	}
	return 0
}

func runExtUninstall(streams IO, args []string) int {
	fs := flag.NewFlagSet("ext uninstall", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir string
	var yes bool
	fs.StringVar(&dir, "dir", "", "extensions root directory (default ~/.we/ext)")
	fs.BoolVar(&yes, "yes", false, "confirm removing the extension directory")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we ext uninstall: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWriteln(streams.Stderr, "we ext uninstall: extension name is required")
		return 2
	}
	name := strings.TrimSpace(rest[0])
	if !yes {
		outWriteln(streams.Stderr, "we ext uninstall: pass --yes to remove the installed extension directory")
		return 2
	}
	cfg := loadDefaultConfig()
	agentDir := cfg.EffectiveAgentDir()
	root := dir
	if root == "" {
		root = cfg.EffectiveExtensionDir()
	}
	if err := ext.Uninstall(root, name); err != nil {
		outWritef(streams.Stderr, "we ext uninstall: %v\n", err)
		return 1
	}
	// Drop any leftover enabled/disabled state for a removed extension.
	if st, err := ext.LoadState(agentDir); err == nil {
		if _, ok := st.Extensions[name]; ok {
			delete(st.Extensions, name)
			_ = ext.SaveState(agentDir, st)
		}
	}
	outWritef(streams.Stdout, "extension uninstalled: %s\n", name)
	return 0
}

// EOF: "ext.go"
