// File: "thinking.go"

package llm

import "strings"

// NormalizeThinking maps a thinking level (off/minimal/low/medium/high/xhigh/max)
// to its canonical lowercase form; unknown/empty returns "".
func NormalizeThinking(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "off":
		return "off"
	case "minimal":
		return "minimal"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	case "xhigh":
		return "xhigh"
	case "max":
		return "max"
	default:
		return ""
	}
}

// ThinkingBudget returns the provider thinking budget for a level (0 = off).
func ThinkingBudget(level string) int {
	switch NormalizeThinking(level) {
	case "minimal":
		return DefaultThinkingBudgetMinimal
	case "low":
		return DefaultThinkingBudgetLow
	case "medium":
		return DefaultThinkingBudgetMedium
	case "high":
		return DefaultThinkingBudgetHigh
	case "xhigh":
		return DefaultThinkingBudgetXHigh
	case "max":
		return DefaultThinkingBudgetMax
	default:
		return 0
	}
}

func anthropicThinking(level string, maxTokens int) map[string]any {
	budget := ThinkingBudget(level)
	if budget <= 0 {
		return nil
	}
	if maxTokens > thinkingBudgetReserve {
		if max := maxTokens - thinkingBudgetReserve; budget > max {
			budget = max
		}
	} else {
		return nil
	}
	if budget < thinkingBudgetReserve {
		budget = thinkingBudgetReserve
	}
	return map[string]any{"type": "enabled", "budget_tokens": budget}
}

func openAIReasoningEffort(level string) string {
	switch NormalizeThinking(level) {
	case "minimal":
		return "minimal"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh", "max":
		return "high"
	default:
		return ""
	}
}

func googleThinkingBudget(level string, maxTokens int) int {
	budget := ThinkingBudget(level)
	if budget <= 0 {
		return 0
	}
	if maxTokens > googleThinkingMinMaxTokens {
		if max := maxTokens / googleThinkingBudgetDivisor; budget > max {
			budget = max
		}
	}
	return budget
}

func ollamaThink(level string) any {
	switch NormalizeThinking(level) {
	case "off", "":
		return nil
	case "minimal", "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh", "max":
		return "high"
	default:
		return nil
	}
}

// EOF: "thinking.go"
