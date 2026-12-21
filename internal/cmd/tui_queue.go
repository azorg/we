// File: "tui_queue.go"

package cmd

import (
	"sync"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
)

type tuiQueuedPrompt struct {
	prompt      string
	attachments []llm.ContentBlock
}

// tuiAgentQueue adapts the active stateful core.Agent queues for the TUI.
// Prompts queued before the goroutine attaches its Agent are buffered and
// flushed on attach; after detach they remain pending for the next run.
type tuiAgentQueue struct {
	mu        sync.Mutex
	active    *core.Agent
	steering  []tuiQueuedPrompt
	followUps []tuiQueuedPrompt
}

func (q *tuiAgentQueue) attach(agent *core.Agent) {
	q.mu.Lock()
	q.active = agent
	steering := q.steering
	followUps := q.followUps
	q.steering = nil
	q.followUps = nil
	q.mu.Unlock()
	for _, item := range steering {
		_ = agent.Steer(item.prompt, item.attachments)
	}
	for _, item := range followUps {
		_ = agent.FollowUp(item.prompt, item.attachments)
	}
}

func (q *tuiAgentQueue) detach(agent *core.Agent) {
	q.mu.Lock()
	if q.active == agent {
		q.active = nil
	}
	q.mu.Unlock()
}

func (q *tuiAgentQueue) Steer(prompt string, attachments []llm.ContentBlock) error {
	return q.enqueue(false, prompt, attachments)
}

func (q *tuiAgentQueue) FollowUp(prompt string, attachments []llm.ContentBlock) error {
	return q.enqueue(true, prompt, attachments)
}

func (q *tuiAgentQueue) enqueue(followUp bool, prompt string, attachments []llm.ContentBlock) error {
	q.mu.Lock()
	active := q.active
	if active != nil {
		q.mu.Unlock()
		if followUp {
			return active.FollowUp(prompt, attachments)
		}
		return active.Steer(prompt, attachments)
	}
	item := tuiQueuedPrompt{prompt: prompt, attachments: append([]llm.ContentBlock(nil), attachments...)}
	if followUp {
		q.followUps = append(q.followUps, item)
	} else {
		q.steering = append(q.steering, item)
	}
	q.mu.Unlock()
	return nil
}

func (q *tuiAgentQueue) QueuedPrompts() (steering, followUps []string) {
	q.mu.Lock()
	active := q.active
	for _, item := range q.steering {
		steering = append(steering, item.prompt)
	}
	for _, item := range q.followUps {
		followUps = append(followUps, item.prompt)
	}
	q.mu.Unlock()
	if active != nil {
		as, af := active.QueuedPrompts()
		steering = append(steering, as...)
		followUps = append(followUps, af...)
	}
	return steering, followUps
}

func (q *tuiAgentQueue) DequeueQueues() (steering, followUps []string) {
	q.mu.Lock()
	active := q.active
	for _, item := range q.steering {
		steering = append(steering, item.prompt)
	}
	for _, item := range q.followUps {
		followUps = append(followUps, item.prompt)
	}
	q.steering = nil
	q.followUps = nil
	q.mu.Unlock()
	if active != nil {
		as, af := active.DequeueQueues()
		steering = append(steering, as...)
		followUps = append(followUps, af...)
	}
	return steering, followUps
}

// EOF: "tui_queue.go"
