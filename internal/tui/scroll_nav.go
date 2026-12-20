// File: "scroll_nav.go"

package tui

func (s *session) scrollHalfUp() {
	s.touchScrollbar()
	step := s.renderedVisible / 2
	if step < 1 {
		step = 1
	}
	s.scroll += step
	if max := len(s.transcript); s.scroll > max {
		s.scroll = max
	}
}

func (s *session) scrollHalfDown() {
	s.touchScrollbar()
	step := s.renderedVisible / 2
	if step < 1 {
		step = 1
	}
	s.scroll -= step
	if s.scroll < 0 {
		s.scroll = 0
	}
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
	s.scroll = targetScroll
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
		s.scroll = 0
		return
	}
	s.touchScrollbar()
	s.scroll = (s.renderedVisible - y) * maxScroll / max(1, s.renderedVisible-1)
	if s.scroll < 0 {
		s.scroll = 0
	}
	if s.scroll > maxScroll {
		s.scroll = maxScroll
	}
}
