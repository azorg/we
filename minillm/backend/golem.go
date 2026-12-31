// File: "golem.go"

package backend

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThiraSoft/golem/chat"
	"github.com/ThiraSoft/golem/engine"
	"github.com/ThiraSoft/golem/sample"
)

// promptBatch is how many prompt positions are fed per forward pass.
const promptBatch = 32

// defaultMaxTokens bounds one answer when the request does not ask for more.
const defaultMaxTokens = 512

// maxAnswerTokens caps one answer regardless of the request limit.
const maxAnswerTokens = 2048

// GolemBackend runs a GGUF checkpoint through the pure-Go golem engine on the
// CPU. One request runs at a time (a single KV cache).
type GolemBackend struct {
	model       *engine.Model
	modelID     string
	contextSize int
	mu          sync.Mutex
}

// Open loads the GGUF file at path with the given context limit.
func Open(path, modelID string, contextSize int) (*GolemBackend, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("backend: model path is required")
	}
	if contextSize <= 0 {
		contextSize = 4096
	}
	m, err := engine.Open(path, contextSize)
	if err != nil {
		return nil, fmt.Errorf("backend: open model: %w", err)
	}
	if modelID == "" {
		modelID = "qwen3-0.6b"
	}
	return &GolemBackend{model: m, modelID: modelID, contextSize: contextSize}, nil
}

// ModelID implements Backend.
func (b *GolemBackend) ModelID() string { return b.modelID }

// ContextWindow implements Backend.
func (b *GolemBackend) ContextWindow() int { return b.contextSize }

// Close implements Backend.
func (b *GolemBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.model == nil {
		return nil
	}
	err := b.model.Close()
	b.model = nil
	return err
}

// Generate implements Backend: renders the conversation with the checkpoint's
// template, prefills the prompt in batches and samples token by token.
func (b *GolemBackend) Generate(ctx context.Context, req Request, emit func(piece string) error) (Result, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.model == nil {
		return Result{}, errors.New("backend: model is closed")
	}
	msgs, err := templateMessages(req.Messages)
	if err != nil {
		return Result{}, err
	}
	rendered, err := b.model.Template.Render(msgs, chat.Options{AddGenerationPrompt: true})
	if err != nil {
		return Result{}, fmt.Errorf("backend: render template: %w", err)
	}
	ids := b.model.Vocab.Encode(rendered, false, true)
	if len(ids) == 0 {
		return Result{}, errors.New("backend: empty prompt")
	}
	if len(ids) >= b.contextSize {
		return Result{}, fmt.Errorf("%w: prompt is %d tokens, context limit is %d", ErrContextOverflow, len(ids), b.contextSize)
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	if maxTokens > maxAnswerTokens {
		maxTokens = maxAnswerTokens
	}
	if room := b.contextSize - len(ids) - 1; maxTokens > room {
		maxTokens = room
	}
	if maxTokens <= 0 {
		return Result{}, fmt.Errorf("%w: no room left in context %d", ErrContextOverflow, b.contextSize)
	}
	b.model.Forward.Reset()
	var hidden []float32
	for at := 0; at < len(ids); at += promptBatch {
		to := min(at+promptBatch, len(ids))
		states := b.model.Forward.ForwardBatch(ids[at:to], at)
		hidden = states[len(states)-1]
	}
	promptTokens := len(ids)
	params := b.model.Sampling
	if req.Temperature != nil {
		params.Temperature = float32(*req.Temperature)
	}
	if req.TopP != nil {
		params.TopP = float32(*req.TopP)
	}
	if req.TopK != nil {
		params.TopK = *req.TopK
	}
	if params.Temperature > 0 {
		params.Seed = randomSeed()
	}
	sampler := sample.New(params)
	sampler.Seed(ids)
	logits := make([]float32, b.model.Vocabulary)
	stop := cleanStops(req.Stop)
	var answer strings.Builder
	finish := "length"
	generated := 0
	for generated < maxTokens && len(ids) < b.contextSize {
		if err := ctx.Err(); err != nil {
			return Result{Text: answer.String(), PromptTokens: promptTokens, CompletionTokens: generated, FinishReason: "stop"}, err
		}
		b.model.Forward.Logits(hidden, logits)
		id := sampler.Pick(logits)
		generated++
		if b.model.Vocab.IsEOG(id) {
			finish = "stop"
			break
		}
		piece := b.model.Vocab.Piece(id, false)
		answer.WriteString(piece)
		text := answer.String()
		if cut, hit := cutAtStop(text, stop); hit {
			cutPiece := piece
			if len(cut) < len(text) {
				before := answer.Len() - len(piece)
				cutPiece = cut[before:]
			}
			if cutPiece != "" && emit != nil {
				if err := emit(cutPiece); err != nil {
					return Result{Text: cut, PromptTokens: promptTokens, CompletionTokens: generated, FinishReason: "stop"}, err
				}
			}
			answer.Reset()
			answer.WriteString(cut)
			finish = "stop"
			break
		}
		if emit != nil {
			if err := emit(piece); err != nil {
				return Result{Text: text, PromptTokens: promptTokens, CompletionTokens: generated, FinishReason: "stop"}, err
			}
		}
		hidden = b.model.Forward.ForwardBatch([]int32{id}, len(ids))[0]
		ids = append(ids, id)
	}
	return Result{
		Text:             answer.String(),
		PromptTokens:     promptTokens,
		CompletionTokens: generated,
		FinishReason:     finish,
	}, nil
}

// randomSeed returns a random sampling seed from the system CSPRNG. A seed
// only decorrelates draws; it never protects a secret, and a fallback keeps
// generation working when the system entropy source is unavailable.
func randomSeed() uint64 {
	var b [8]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		return uint64(time.Now().UnixNano())
	}
	return binary.LittleEndian.Uint64(b[:])
}

// templateMessages maps chat turns to the engine's message shape. Tool and
// developer roles are folded to user and system respectively.
func templateMessages(in []Message) ([]chat.Message, error) {
	if len(in) == 0 {
		return nil, errors.New("backend: at least one message is required")
	}
	out := make([]chat.Message, 0, len(in))
	for _, m := range in {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		switch role {
		case "system", "developer":
			role = "system"
		case "user", "tool":
			role = "user"
		case "assistant", "model":
			role = "assistant"
		default:
			return nil, fmt.Errorf("backend: unsupported role %q", m.Role)
		}
		out = append(out, chat.Message{Role: role, Content: m.Content})
	}
	return out, nil
}

// cleanStops returns the non-empty stop strings.
func cleanStops(stops []string) []string {
	out := make([]string, 0, len(stops))
	for _, s := range stops {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// cutAtStop returns the text before the earliest stop string and whether one
// occurred.
func cutAtStop(text string, stop []string) (string, bool) {
	best := -1
	for _, s := range stop {
		if i := strings.Index(text, s); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	if best < 0 {
		return text, false
	}
	return text[:best], true
}

// EOF: "golem.go"
