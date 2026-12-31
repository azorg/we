// File: "ext_index_host.go"

package cmd

import (
	"context"
	"fmt"

	"github.com/azorg/we/internal/idxbroker"
	"github.com/azorg/we/internal/idxstore"
	"github.com/azorg/we/pkg/ext"
)

// wireIndexCapabilities connects a Lua index provider to the restricted
// workspace broker, the private per-provider index database and the per-call
// permission grant. Failures leave only the affected capability nil so the
// extension fails closed without breaking other extensions.
func wireIndexCapabilities(caps *ext.LuaCapabilities, luaOpts *ext.LuaOptions, host *extHost, logAgentDir, extPath string, m ext.Manifest, workspace string, decl ext.IndexDecl, quotaBytes int64, warnings *[]string) {
	if caps == nil || luaOpts == nil {
		return
	}
	broker, err := idxbroker.New(workspace, idxbroker.Options{})
	if err != nil {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index workspace broker: %v", m.Name, err))
	} else {
		caps.IndexScan = func(ctx context.Context, extensions []string, limit int) ([]ext.IndexFileInfo, bool, error) {
			files, truncated, scanErr := broker.Scan(ctx, extensions, limit)
			if scanErr != nil {
				return nil, false, scanErr
			}
			out := make([]ext.IndexFileInfo, 0, len(files))
			for _, file := range files {
				out = append(out, ext.IndexFileInfo{Path: file.Path, Size: file.Size, ModTime: file.ModTime})
			}
			return out, truncated, nil
		}
		caps.IndexRead = func(ctx context.Context, path string) (string, error) {
			data, readErr := broker.Read(ctx, path)
			if readErr != nil {
				return "", readErr
			}
			return string(data), nil
		}
		caps.IndexFingerprint = func(ctx context.Context, paths []string) ([]ext.IndexFingerprint, error) {
			prints, printErr := broker.Fingerprint(ctx, paths)
			if printErr != nil {
				return nil, printErr
			}
			out := make([]ext.IndexFingerprint, 0, len(prints))
			for _, print := range prints {
				out = append(out, ext.IndexFingerprint{Path: print.Path, SHA256: print.SHA256, Size: print.Size, ModTime: print.ModTime})
			}
			return out, nil
		}
	}
	store, err := idxstore.New(idxstore.Options{QuotaBytes: quotaBytes})
	if err != nil {
		appendIndexWarning(warnings, fmt.Sprintf("extension %q index store: %v", m.Name, err))
	} else {
		providerID := decl.ID
		root := workspace
		caps.IndexDBOpen = func(ctx context.Context, id string) (ext.DBHandle, error) {
			if id != providerID {
				return nil, fmt.Errorf("index provider id mismatch")
			}
			return store.Open(ctx, providerID, root)
		}
		caps.IndexDBBytes = func(ctx context.Context, id string) (int64, error) {
			if id != providerID {
				return 0, fmt.Errorf("index provider id mismatch")
			}
			return store.TotalBytes(providerID, root)
		}
	}
	grant := host.capabilityGrant(logAgentDir, extPath, m, "index")
	luaOpts.IndexGrant = func() bool {
		return grant != nil && grant(workspace) != ""
	}
	luaOpts.IndexTimeout = ext.DefaultIndexTimeout
	luaOpts.Capabilities = *caps
}

// EOF: "ext_index_host.go"
