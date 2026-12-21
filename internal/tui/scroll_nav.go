// File: "scroll_nav.go"

package tui

func (s *session) scrollHalfUp() {
	s.touchScrollbar()
	step := s.renderedVisible / 2
	if step < 1 {
		step = 1
	}
	next := s.scroll + step
	if max := len(s.transcript); next > max {
		next = max
	}
	s.setScrollOffset(next)
}

func (s *session) scrollHalfDown() {
	s.touchScrollbar()
	step := s.renderedVisible / 2
	if step < 1 {
		step = 1
	}
	s.setScrollOffset(s.scroll - step)
}

// setScrollOffset records a transcript offset from the tail. Any non-zero
// offset pauses follow-end and anchors the absolute top transcript line so
// later output, status height changes or wrapping keep the same viewport.
func (s *session) setScrollOffset(scroll int) {
	if scroll < 0 {
		scroll = 0
	}
	s.scroll = scroll
	s.followPaused = scroll > 0
	if !s.followPaused {
		s.scrollAnchor = 0
		return
	}
	anchor := 0
	if len(s.renderedAll) > 0 && s.renderedVisible > 0 {
		anchor = len(s.renderedAll) - scroll - s.renderedVisible
		if anchor < 0 {
			anchor = 0
		}
	}
	s.scrollAnchor = anchor
}

// resetScrollFollow returns the transcript viewport to the live tail and
// restores follow-end for a new or replaced transcript.
func (s *session) resetScrollFollow() {
	s.scroll = 0
	s.followPaused = false
	s.scrollAnchor = 0
}

// promptJump moves the viewport to the previous (dir<0) or next (dir>0)
// prompt boundary recorded during transcript rendering (OSC 133 A/B lines).
func (s *session) promptJump(dir int) {
	if len(s.renderedPromptLines) == 0 || len(s.renderedAll) == 0 {
		return
	}
	s.touchScrollbar()
	curTop := s.renderedStart
	target := -1
	if dir < 0 {
		for _, line := range s.renderedPromptLines {
			if line < curTop {
				target = line
			}
		}
		if target < 0 {
			return
		}
	} else {
		currentBottom := curTop + s.renderedVisible - 1
		for _, line := range s.renderedPromptLines {
			if line > currentBottom {
				target = line
				break
			}
		}
		if target < 0 {
			return
		}
	}
	targetScroll := len(s.renderedAll) - (target + s.renderedVisible)
	if targetScroll < 0 {
		targetScroll = 0
	}
	s.setScrollOffset(targetScroll)
}

// EOF: "scroll_nav.go"

// jumpScrollbar maps a click/drag at screen row y on the scrollbar track to a
// transcript scroll offset.
func (s *session) jumpScrollbar(y int) {
	if s.renderedVisible < 1 || len(s.renderedAll) == 0 {
		return
	}
	if y < 1 {
		y = 1
	}
	if y > s.renderedVisible {
		y = s.renderedVisible
	}
	total := len(s.renderedAll)
	maxScroll := total - s.renderedVisible
	if maxScroll <= 0 {
		s.setScrollOffset(0)
		return
	}
	s.touchScrollbar()
	next := (s.renderedVisible - y) * maxScroll / max(1, s.renderedVisible-1)
	if next > maxScroll {
		next = maxScroll
	}
	s.setScrollOffset(next)
}
