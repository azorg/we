// File: "idx_output.go"

package core

import (
	"slices"

	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/llm"
)

// boundOutboundIndexResults applies the model's 16 KiB budget to the masked
// copy of idx results. The tool already applied its own budget before writing
// the transcript; only the rows in that transcript are available here.
func boundOutboundIndexResults(original llm.Request, outbound *llm.Request) {
	var calls map[string]bool
	messagesCopied := false
	for i, msg := range original.Messages {
		blocks, _ := msg.Content.([]llm.ContentBlock)
		masked, _ := outbound.Messages[i].Content.([]llm.ContentBlock)
		copied := false
		for j, b := range blocks {
			switch b.Type {
			case "tool_use":
				if b.Name == "idx" && calls == nil {
					calls = make(map[string]bool)
				}
				if calls != nil {
					calls[b.ID] = b.Name == "idx"
				}
			case "tool_result":
				if !calls[b.ToolUseID] {
					continue
				}
				content := idxsvc.ReboundAgentOutput(b.Content, masked[j].Content, idxsvc.AgentOutputBytes)
				if content == masked[j].Content {
					continue
				}
				if !copied {
					masked = slices.Clone(masked)
					copied = true
				}
				masked[j].Content = content
			}
		}
		if copied {
			if !messagesCopied {
				outbound.Messages = slices.Clone(outbound.Messages)
				messagesCopied = true
			}
			outbound.Messages[i].Content = masked
		}
	}
}

// EOF: "idx_output.go"
