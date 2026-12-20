// File: "queue_test.go"

package tui

import "github.com/azorg/we/internal/llm"

type fakeQueueController struct {
	steering  []string
	followUps []string
}

func (f *fakeQueueController) Steer(prompt string, _ []llm.ContentBlock) error {
	f.steering = append(f.steering, prompt)
	return nil
}

func (f *fakeQueueController) FollowUp(prompt string, _ []llm.ContentBlock) error {
	f.followUps = append(f.followUps, prompt)
	return nil
}

func (f *fakeQueueController) QueuedPrompts() (steering, followUps []string) {
	return append([]string(nil), f.steering...), append([]string(nil), f.followUps...)
}

func (f *fakeQueueController) DequeueQueues() (steering, followUps []string) {
	steering, followUps = f.steering, f.followUps
	f.steering, f.followUps = nil, nil
	return steering, followUps
}

// EOF: "queue_test.go"
