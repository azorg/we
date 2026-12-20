// File: "agent_queue.go"

package core

// DequeueQueues removes and returns all pending steering and follow-up
// prompts. TUI/frontends use it for Alt+Up/Esc queue return semantics while
// keeping queue ownership in the core Agent.
func (a *Agent) DequeueQueues() (steering, followUps []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, q := range a.steering {
		steering = append(steering, q.prompt)
	}
	for _, q := range a.followUps {
		followUps = append(followUps, q.prompt)
	}
	a.steering = nil
	a.followUps = nil
	return steering, followUps
}

// EOF: "agent_queue.go"
