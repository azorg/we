// File: "queue_test.go"

package tui

import (
	"errors"
	"slices"
	"testing"

	"github.com/azorg/we/internal/llm"
)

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

type rejectingQueue struct {
	fakeQueueController
}

func (*rejectingQueue) Steer(string, []llm.ContentBlock) error {
	return errors.New("steering queue full")
}

func (*rejectingQueue) FollowUp(string, []llm.ContentBlock) error {
	return errors.New("follow-up queue full")
}

func TestQueuePanelAndRejectedPrompts(t *testing.T) {
	s := &session{opts: Options{WorkDir: t.TempDir()}, editBuffer: []rune("draft")}
	s.queueInput(" \t ", false)
	if len(s.transcript) != 0 || s.hasQueued() {
		t.Fatalf("blank input should not notify or add an item: %q", s.transcript)
	}
	last := func(want string) {
		t.Helper()
		if n := len(s.transcript); n == 0 || s.transcript[n-1] != want {
			t.Fatalf("last transcript line should be %q, got %q", want, s.transcript)
		}
	}
	s.queueInput("not queued", true)
	last("error: queue unavailable")
	s.queue = &rejectingQueue{}
	s.queueInput("@missing.txt", false)
	last("error: @missing.txt: file not found")
	s.queueInput("reject", false)
	last("error: steering queue full")
	s.queueInput("reject", true)
	last("error: follow-up queue full")
	if s.hasQueued() || len(s.pendingZoneLines()) != 0 {
		t.Errorf("rejected prompts appeared in queue: %q", s.pendingZoneLines())
	}
	s.queue = &fakeQueueController{}
	s.queueInput(" steer ", false)
	last("queued steering: steer")
	s.queueInput(" follow ", true)
	last("queued follow-up: follow")
	if want := []string{"Steering: steer", "Follow-up: follow", "Alt+Up return queue · Esc abort"}; !s.hasQueued() || !slices.Equal(s.pendingZoneLines(), want) {
		t.Errorf("pending zone = %q, want %q", s.pendingZoneLines(), want)
	}
	if got := s.dequeueToEditor(); got != "returned 2 queued message(s) to editor" || string(s.editBuffer) != "draft\nsteer\nfollow" || s.cursor != 18 || s.hasQueued() {
		t.Errorf("dequeue = %q, editor %q at %d, queued = %t", got, s.editBuffer, s.cursor, s.hasQueued())
	}
}

// EOF: "queue_test.go"
