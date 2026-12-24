// File: "snapshot.go"

package tools

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// SnapshotMeta describes one pre-change file snapshot.
type SnapshotMeta struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Rel     string `json:"rel,omitempty"`
	Existed bool   `json:"existed"`
	Time    string `json:"time"`
}

// snapshotBeforeWrite stores the current file content under dir/<id>/ before
// a write/edit operation (REQ-SEC-039). It returns the snapshot ID.
func snapshotBeforeWrite(path, workDir, dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	// #nosec G304 -- snapshot source path resolved by the write/edit tool
	data, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	var rnd [4]byte
	if _, rerr := rand.Read(rnd[:]); rerr != nil {
		return "", rerr
	}
	id := time.Now().UTC().Format("20060102T150405.000000000") + "-" + hex.EncodeToString(rnd[:])
	sdir := filepath.Join(dir, id)
	if err := os.MkdirAll(sdir, snapshotDirPerm); err != nil {
		return "", err
	}
	meta := SnapshotMeta{ID: id, Path: path, Existed: existed, Time: time.Now().UTC().Format(time.RFC3339Nano)}
	if rel, rerr := filepath.Rel(workDir, path); rerr == nil && rel != "" && rel != "." && !filepath.IsAbs(rel) {
		meta.Rel = rel
	}
	if existed {
		// #nosec G703 -- snapshot file path under the fixed snapshot directory
		if err := os.WriteFile(filepath.Join(sdir, "content"), data, snapshotFilePerm); err != nil {
			_ = os.RemoveAll(sdir)
			return "", err
		}
	}
	mb, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		_ = os.RemoveAll(sdir)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(sdir, "meta.json"), append(mb, '\n'), snapshotFilePerm); err != nil {
		_ = os.RemoveAll(sdir)
		return "", err
	}
	return id, nil
}

// ListSnapshots returns snapshot metadata sorted newest-first.
func ListSnapshots(dir string) ([]SnapshotMeta, error) {
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []SnapshotMeta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		// #nosec G304 -- snapshot metadata/content under the fixed snapshot directory
		data, err := os.ReadFile(filepath.Join(dir, e.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var m SnapshotMeta
		if json.Unmarshal(data, &m) == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out, nil
}

// RestoreSnapshot restores one snapshot by ID. Existing files are overwritten
// atomically; files created after a non-existing snapshot are removed.
func RestoreSnapshot(dir, id string) (SnapshotMeta, error) {
	if dir == "" {
		return SnapshotMeta{}, fmt.Errorf("snapshots directory is not configured")
	}
	if id == "" || filepath.Base(id) != id {
		return SnapshotMeta{}, fmt.Errorf("invalid snapshot id")
	}
	sdir := filepath.Join(dir, id)
	// #nosec G304 -- snapshot metadata/content under the fixed snapshot directory
	data, err := os.ReadFile(filepath.Join(sdir, "meta.json"))
	if err != nil {
		return SnapshotMeta{}, fmt.Errorf("snapshot %s: %w", id, err)
	}
	var m SnapshotMeta
	if err := json.Unmarshal(data, &m); err != nil {
		return SnapshotMeta{}, err
	}
	if !m.Existed {
		if err := os.Remove(m.Path); err != nil && !os.IsNotExist(err) {
			return m, err
		}
		return m, nil
	}
	// #nosec G304 -- snapshot metadata/content under the fixed snapshot directory
	content, err := os.ReadFile(filepath.Join(sdir, "content"))
	if err != nil {
		return m, err
	}
	// #nosec G301 -- restore recreates the workspace directory (0755 default)
	if err := os.MkdirAll(filepath.Dir(m.Path), dirPerm); err != nil {
		return m, err
	}
	tmp := m.Path + ".restore.tmp"
	// #nosec G306 G703 -- restore writes the target path stored by the tool snapshot
	if err := os.WriteFile(tmp, content, filePerm); err != nil {
		return m, err
	}
	if err := os.Rename(tmp, m.Path); err != nil {
		_ = os.Remove(tmp)
		return m, err
	}
	return m, nil
}

// EOF: "snapshot.go"
