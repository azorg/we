// File: "const.go"

package tui

import (
	"time"

	"github.com/azorg/we/internal/config"
)

// Immutable TUI contract constants: timings, capacities, layout bounds and
// protocol thresholds shared by input, rendering and settings code.
const (
	// spinnerTickInterval is the Working braille spinner frame period.
	spinnerTickInterval = 100 * time.Millisecond
	// streamFrameInterval throttles stream-driven full redraws so a burst of
	// deltas cannot starve keyboard input; echo/resize/approval render at once.
	streamFrameInterval = 50 * time.Millisecond
	// streamEventBatch bounds stream events applied per loop pass before the
	// loop polls keyboard input and considers a redraw.
	streamEventBatch = 64
	// inputPollTimeout bounds the key poll while work is active so queued
	// stream events, spinner ticks and redraws are serviced promptly.
	inputPollTimeout = 30 * time.Millisecond
	// inputReadTimeout bounds a blocking raw-mode key read.
	inputReadTimeout = 100 * time.Millisecond
	// pasteReadTimeout bounds reading a bracketed-paste chunk.
	pasteReadTimeout = 250 * time.Millisecond
	// sequenceReadTimeout bounds reading the bytes of an escape sequence.
	sequenceReadTimeout = 50 * time.Millisecond
	// doublePressWindow detects double Escape / Ctrl+C presses.
	doublePressWindow = 500 * time.Millisecond
	// scrollbarFlashDuration keeps the auto scrollbar visible after scrolling.
	scrollbarFlashDuration = time.Second
	// shellFallbackTimeout bounds a shell command when limits are zero.
	shellFallbackTimeout = time.Duration(config.DefaultBashTimeoutMS) * time.Millisecond
	// wizardKeyStep is the wizard step used to capture keybindings.
	wizardKeyStep = 7
	// maxKillRing bounds the editor kill ring.
	maxKillRing = 50
	// maxUndoStack bounds the editor undo history.
	maxUndoStack = 100
	// maxAtFileBytes caps bytes read from an @file attachment.
	maxAtFileBytes = 256 * 1024
	// maxPasteLines and maxPasteRunes switch a large paste to an atomic marker.
	maxPasteLines = 10
	maxPasteRunes = 1000
	// maxPasteLineScan bounds scanning a paste for line count.
	maxPasteLineScan = 64
	// maxPasteSnapshotBytes bounds the saved paste snapshot.
	maxPasteSnapshotBytes = 256
	// maxPreviewRunes truncates one-line command previews.
	maxPreviewRunes = 60
	// maxNotifications bounds queued UI notifications.
	maxNotifications = 50
	// maxResourceLines bounds the resource list in the startup banner.
	maxResourceLines = 20
	// maxDebugInputRunes bounds /debug input preview.
	maxDebugInputRunes = 100
	// scrollWheelUp and scrollWheelDown are SGR mouse button codes.
	scrollWheelUp   = 64
	scrollWheelDown = 65
	// scrollMaxOffset is the sentinel for jumping to the top of the transcript.
	scrollMaxOffset = 1 << 30
	// pageScrollLines and pageScrollReserve compute PageUp/PageDown distance.
	pageScrollLines   = 10
	pageScrollReserve = 5
	// minTerminalCols and minTerminalRows are the layout lower bounds.
	minTerminalCols = 20
	minTerminalRows = 20
	// compactTerminalCols and compactTerminalRows select the compact footer,
	// and fullTerminalCols/fullTerminalRows restore the full layout.
	compactTerminalCols = 40
	compactTerminalRows = 10
	fullTerminalCols    = 80
	fullTerminalRows    = 24
	// minLayoutRows is the minimum layout height before reducing the footer.
	minLayoutRows = 6
	// maxPopupHeightDivisor caps the editor popup height at half the rows.
	maxPopupHeightDivisor = 2
	// minPopupHeight and minPopupWidth bound the editor popup.
	minPopupHeight = 2
	minPopupWidth  = 20
	// maxCompletionResults bounds completion candidate lists.
	maxCompletionResults = 4
	// maxVisibleCompletions bounds visible completion rows.
	maxVisibleCompletions = 5
	// footerWidthTierRow switches the footer to the three-row layout.
	footerWidthTierRow = 10
	// footerExtra*Cols are minimum terminal widths for footer fields.
	footerModeCols  = 50
	footerThinkCols = 58
	footerSessCols  = 66
	footerCtxCols   = 74
	footerCostCols  = 80
	// notificationPollWait bounds a UI idle poll.
	notificationPollWait = 100 * time.Millisecond
	// menuWrapWidth and maxCommandDescWidth bound menu/help text.
	menuWrapWidth       = 78
	maxCommandDescWidth = 72
	// tokensPerKilo/tokensPerMega and compactNumberThreshold format token counts.
	tokensPerKilo          = 1000
	tokensPerMega          = 1000000
	compactNumberThreshold = 10
	// percentScale converts fractions to percentages.
	percentScale = 100
	// maxSGRColor and hexColorLen bound theme color conversion.
	maxSGRColor = 255
	hexColorLen = 7
	// configDirPerm and configFilePerm set generated config file modes.
	configDirPerm  = 0o700
	configFilePerm = 0o600
)

// EOF: "const.go"
