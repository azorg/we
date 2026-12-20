// File: "store.go"

package session

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/azorg/we/internal/llm"
)

// NewID returns a unique session identifier.
func NewID() string {
	var b [sessionIDBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf(fallbackIDLayout, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s-%s", time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(b[:]))
}

// DefaultDir returns the session directory (WE_SESSION_DIR or ~/.we/sessions).
func DefaultDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_SESSION_DIR")); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(DefaultAgentDirName, DefaultSessionsDirName)
	}
	return filepath.Join(home, DefaultAgentDirName, DefaultSessionsDirName)
}

// FileStore stores one JSONL file per session.
type FileStore struct {
	// Dir is the sessions directory.
	Dir string
}

// NewFileStore returns a store in dir (or DefaultDir when dir is empty).
func NewFileStore(dir string) *FileStore {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return &FileStore{Dir: dir}
}

// Save writes the session atomically.
func (s *FileStore) Save(_ context.Context, sess *Session) error {
	if sess == nil {
		return errors.New("session: nil session")
	}
	if sess.Header.ID == "" {
		sess.Header.ID = NewID()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if sess.Header.Created == "" {
		sess.Header.Created = now
	}
	sess.Header.Updated = now
	sess.Header.Type = "header"
	sess.Header.Version = sessionVersion
	if err := os.MkdirAll(s.Dir, sessionDirPerm); err != nil {
		return fmt.Errorf("session: mkdir: %w", err)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	if err := enc.Encode(sess.Header); err != nil {
		return fmt.Errorf("session: encode header: %w", err)
	}
	for _, msg := range sess.Messages {
		if err := enc.Encode(msg); err != nil {
			return fmt.Errorf("session: encode message: %w", err)
		}
	}
	for _, entry := range sess.Custom {
		entry.Type = "custom"
		if err := enc.Encode(entry); err != nil {
			return fmt.Errorf("session: encode custom entry: %w", err)
		}
	}
	path := s.path(sess.Header.ID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), sessionFilePerm); err != nil {
		return fmt.Errorf("session: write: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("session: rename: %w", err)
	}
	return nil
}

// Load reads a session by ID or path.
func (s *FileStore) Load(_ context.Context, id string) (*Session, error) {
	path := id
	if !strings.ContainsRune(id, os.PathSeparator) {
		path = s.path(id)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("session: open: %w", err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, scannerInitialBuffer), scannerMaxBuffer)
	var sess *Session
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if sess == nil {
			var h Header
			if err := json.Unmarshal([]byte(line), &h); err != nil {
				return nil, fmt.Errorf("session: decode header: %w", err)
			}
			if h.Type != "header" {
				return nil, errors.New("session: invalid header")
			}
			sess = &Session{Header: h}
			continue
		}
		var kind struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(line), &kind); err != nil {
			return nil, fmt.Errorf("session: decode entry: %w", err)
		}
		if kind.Type == "custom" {
			var entry CustomEntry
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				return nil, fmt.Errorf("session: decode custom entry: %w", err)
			}
			if strings.TrimSpace(entry.CustomType) == "" {
				return nil, errors.New("session: custom entry missing customType")
			}
			sess.Custom = append(sess.Custom, entry)
			continue
		}
		var msg llm.Message
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return nil, fmt.Errorf("session: decode message: %w", err)
		}
		msg.Content = normalizeMessageContent(msg.Content)
		sess.Messages = append(sess.Messages, msg)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("session: read: %w", err)
	}
	if sess == nil {
		return nil, errors.New("session: empty session file")
	}
	return sess, nil
}

// Latest returns the most recently updated session for cwd.
func (s *FileStore) Latest(ctx context.Context, cwd string) (*Session, error) {
	infos, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	if len(infos) == 0 {
		return nil, os.ErrNotExist
	}
	var match *Info
	for i := range infos {
		if infos[i].Cwd == cwd {
			if match == nil || infos[i].Updated.After(match.Updated) {
				match = &infos[i]
			}
		}
	}
	if match == nil {
		return nil, os.ErrNotExist
	}
	return s.Load(ctx, match.ID)
}

// List returns sessions sorted by Updated descending.
func (s *FileStore) List(ctx context.Context) ([]Info, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("session: list: %w", err)
	}
	var out []Info
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".jsonl")
		sess, err := s.Load(ctx, id)
		if err != nil {
			continue
		}
		updated, _ := time.Parse(time.RFC3339Nano, sess.Header.Updated)
		out = append(out, Info{
			ID: sess.Header.ID, Cwd: sess.Header.Cwd, Model: sess.Header.Model,
			Name: sess.Header.Name, Messages: len(sess.Messages), Updated: updated,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

func (s *FileStore) path(id string) string {
	return filepath.Join(s.Dir, id+".jsonl")
}

// Delete removes a session by ID.
func (s *FileStore) Delete(_ context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("session: id is required")
	}
	if err := os.Remove(s.path(id)); err != nil {
		return fmt.Errorf("session: delete: %w", err)
	}
	return nil
}

// Rename sets the human-readable name of a session.
func (s *FileStore) Rename(ctx context.Context, id, name string) (*Session, error) {
	sess, err := s.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	sess.Header.Name = strings.TrimSpace(name)
	if err := s.Save(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// Fork creates a copy of a session with a new ID and the given optional name.
// Fork copies a session into a new ID with all messages.
func (s *FileStore) Fork(ctx context.Context, id, name string) (*Session, error) {
	return s.ForkPrefix(ctx, id, name, 0)
}

// ForkPrefix copies a session into a new ID keeping only the first keep
// messages (keep <= 0 keeps the full history).
func (s *FileStore) ForkPrefix(ctx context.Context, id, name string, keep int) (*Session, error) {
	sess, err := s.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	msgs := append([]llm.Message(nil), sess.Messages...)
	if keep > 0 && keep < len(msgs) {
		msgs = msgs[:keep]
	}
	fork := &Session{
		Header: Header{
			ID:      NewID(),
			Cwd:     sess.Header.Cwd,
			Model:   sess.Header.Model,
			Name:    strings.TrimSpace(name),
			Version: sessionVersion,
		},
		Messages: msgs,
		Custom:   CopyCustom(sess.Custom),
	}
	if err := s.Save(ctx, fork); err != nil {
		return nil, err
	}
	return fork, nil
}

// Export writes a session as JSONL to w (payload is exactly the session file format).
func (s *FileStore) Export(ctx context.Context, id string, w io.Writer) error {
	sess, err := s.Load(ctx, id)
	if err != nil {
		return err
	}
	if sess.Header.ID == "" {
		sess.Header.ID = id
	}
	enc := json.NewEncoder(w)
	if err := enc.Encode(sess.Header); err != nil {
		return err
	}
	for _, msg := range sess.Messages {
		if err := enc.Encode(msg); err != nil {
			return err
		}
	}
	for _, entry := range sess.Custom {
		entry.Type = "custom"
		if err := enc.Encode(entry); err != nil {
			return err
		}
	}
	return nil
}

// Import reads a JSONL session from path and stores it, preserving its ID/cwd.
// When the ID already exists, a new ID is assigned unless overwrite is true.
func (s *FileStore) Import(ctx context.Context, path string, overwrite bool) (*Session, error) {
	sess, err := s.Load(ctx, path)
	if err != nil {
		return nil, err
	}
	if sess.Header.ID == "" {
		sess.Header.ID = NewID()
	}
	if _, statErr := os.Stat(s.path(sess.Header.ID)); statErr == nil && !overwrite {
		sess.Header.ID = NewID()
	}
	if err := s.Save(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// normalizeMessageContent restores structured content blocks after JSON
// decoding so history masking/tool handling sees []llm.ContentBlock instead of
// []any maps.
func normalizeMessageContent(content any) any {
	if content == nil {
		return nil
	}
	if _, ok := content.(string); ok {
		return content
	}
	raw, err := json.Marshal(content)
	if err != nil {
		return content
	}
	var blocks []llm.ContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return content
	}
	return blocks
}

// EOF: "store.go"
