// File: "terminal_image.go"

package tui

import (
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/markdown"
)

// ImageProtocol names an inline image protocol a terminal can display.
type ImageProtocol string

const (
	// ImageProtocolNone means inline images are not available.
	ImageProtocolNone ImageProtocol = ""

	// ImageProtocolKitty selects the Kitty graphics protocol (ESC _G).
	ImageProtocolKitty ImageProtocol = "kitty"

	// ImageProtocolITerm2 selects the iTerm2 inline image protocol
	// (ESC ]1337;File=).
	ImageProtocolITerm2 ImageProtocol = "iterm2"
)

const (
	// kittyImagePrefix starts a Kitty graphics escape sequence (APC).
	kittyImagePrefix = "\x1b_G"

	// iterm2ImagePrefix starts an iTerm2 inline image escape sequence (OSC).
	iterm2ImagePrefix = "\x1b]1337;File="

	// kittyImageChunkSize is the largest base64 payload carried by one Kitty
	// graphics chunk (pi-tui encodeKitty).
	kittyImageChunkSize = 4096

	// maxInlineImageWidthCells bounds a positive configured inline image
	// width; zero means the full available transcript width.
	maxInlineImageWidthCells = 200

	// inlineImageWidthMargin keeps two cells free between an image and the
	// transcript edge/scrollbar column (pi-tui Image.render width-2).
	inlineImageWidthMargin = 2

	// maxKittyImageMetaEntries bounds the Kitty image metadata table.
	maxKittyImageMetaEntries = 512

	// maxImageEscapeCacheEntries bounds the encoded-escape cache.
	maxImageEscapeCacheEntries = 64

	// maxImageScanRows bounds the backward scan for an image anchor that
	// scrolled above the transcript viewport.
	maxImageScanRows = 64

	// deleteAllKittyPlacements removes every Kitty placement while keeping the
	// uploaded image data, so placements can be re-sent after a layout change.
	deleteAllKittyPlacements = "\x1b_Ga=d,d=a,q=2\x1b\\"
)

// ImageCellSize is the pixel size of one terminal cell, needed to scale an
// image into terminal cells.
type ImageCellSize struct {
	// WidthPx is the cell width in pixels.
	WidthPx int

	// HeightPx is the cell height in pixels.
	HeightPx int
}

// defaultImageCellSize is the fallback cell geometry used until the terminal
// answers the cell-size query (pi-tui default 9x18).
var defaultImageCellSize = ImageCellSize{WidthPx: 9, HeightPx: 18}

// ImageEnv is the terminal environment used for inline image capability
// detection; tests inject a fake environment instead of the process one.
type ImageEnv struct {
	// Getenv returns one environment variable (os.Getenv when nil).
	Getenv func(string) string

	// GOOS overrides the platform for Windows console detection (runtime.GOOS
	// when empty).
	GOOS string
}

// imageEnv is the environment inline image capabilities are detected from.
var imageEnv = ImageEnv{Getenv: os.Getenv}

// lookup reads one environment variable through the injected getter.
func (e ImageEnv) lookup(name string) string {
	if e.Getenv != nil {
		return e.Getenv(name)
	}
	return os.Getenv(name)
}

// detectImageProtocol resolves the inline image protocol from the configuration
// and the environment. An explicit terminal.images setting (kitty/iterm2/false)
// overrides environment detection, terminal.showImages=false disables inline
// images entirely, and auto/empty falls back to the environment (pi-tui
// detectCapabilities).
func detectImageProtocol(env ImageEnv, configuredImages string, showImages bool) ImageProtocol {
	if !showImages {
		return ImageProtocolNone
	}
	switch strings.ToLower(strings.TrimSpace(configuredImages)) {
	case "false":
		return ImageProtocolNone
	case "kitty":
		return ImageProtocolKitty
	case "iterm2":
		return ImageProtocolITerm2
	}
	return detectImageProtocolFromEnv(env)
}

// detectImageProtocolFromEnv mirrors pi-tui's environment detection matrix:
// tmux/screen never forward inline images, Kitty/Ghostty/WezTerm/Warp/Herdr/
// Rex/Orca panes speak the Kitty graphics protocol, iTerm2 has its own inline
// protocol and every unknown terminal keeps the text fallback.
// imagesEnvBlocked reports whether the environment makes inline graphics
// unreliable: tmux and screen do not forward image protocols (pi-tui parity
// matrix), so images stay off unless explicitly configured.
func imagesEnvBlocked(env ImageEnv) bool {
	term := strings.ToLower(env.lookup("TERM"))
	return env.lookup("TMUX") != "" || strings.HasPrefix(term, "tmux") || strings.HasPrefix(term, "screen")
}

func detectImageProtocolFromEnv(env ImageEnv) ImageProtocol {
	termProgram := strings.ToLower(env.lookup("TERM_PROGRAM"))
	terminalEmulator := strings.ToLower(env.lookup("TERMINAL_EMULATOR"))
	term := strings.ToLower(env.lookup("TERM"))
	// Image protocols are unreliable under tmux, so images stay off there.
	if imagesEnvBlocked(env) {
		return ImageProtocolNone
	}
	// Herdr and Rex forward the Kitty graphics protocol. They are checked
	// before the outer-terminal variables because KITTY_WINDOW_ID can leak
	// into their panes.
	if termProgram == "herdr" || termProgram == "rex" {
		return ImageProtocolKitty
	}
	// Orca advertises Kitty graphics only through ORCA_IMAGE_PROTOCOL; require
	// both signals so releases predating the advertisement keep the text
	// fallback instead of reserving rows nothing renders.
	if termProgram == "orca" && strings.ToLower(env.lookup("ORCA_IMAGE_PROTOCOL")) == "kitty" {
		return ImageProtocolKitty
	}
	if env.lookup("KITTY_WINDOW_ID") != "" || termProgram == "kitty" {
		return ImageProtocolKitty
	}
	if termProgram == "ghostty" || strings.Contains(term, "ghostty") || env.lookup("GHOSTTY_RESOURCES_DIR") != "" {
		return ImageProtocolKitty
	}
	if env.lookup("WEZTERM_PANE") != "" || termProgram == "wezterm" {
		return ImageProtocolKitty
	}
	if termProgram == "warpterminal" || env.lookup("WARP_SESSION_ID") != "" || env.lookup("WARP_TERMINAL_SESSION_UUID") != "" {
		return ImageProtocolKitty
	}
	if env.lookup("ITERM_SESSION_ID") != "" || termProgram == "iterm.app" {
		return ImageProtocolITerm2
	}
	// Windows Terminal, Alacritty, VSCode/Zed, JetBrains terminals and the
	// Windows console have no supported inline image protocol; unknown
	// terminals stay conservative and keep the text fallback.
	if terminalEmulator == "jetbrains-jediterm" {
		return ImageProtocolNone
	}
	return ImageProtocolNone
}

// imageCellSizeQuery returns the CSI 16 t cell-size query.
func imageCellSizeQuery() string { return "\x1b[16t" }

// parseCellSizeResponse decodes a CSI 6 ; height ; width t reply, the shape
// terminals return for the CSI 16 t cell-size query. Both the bare CSI tail and
// the full ESC [ ... t sequence are accepted.
func parseCellSizeResponse(seq string) (ImageCellSize, bool) {
	seq = strings.TrimPrefix(seq, "\x1b[")
	if !strings.HasSuffix(seq, "t") {
		return ImageCellSize{}, false
	}
	parts := strings.Split(strings.TrimSuffix(seq, "t"), ";")
	if len(parts) != 3 || parts[0] != "6" {
		return ImageCellSize{}, false
	}
	height, err := strconv.Atoi(parts[1])
	if err != nil || height <= 0 {
		return ImageCellSize{}, false
	}
	width, err := strconv.Atoi(parts[2])
	if err != nil || width <= 0 {
		return ImageCellSize{}, false
	}
	return ImageCellSize{WidthPx: width, HeightPx: height}, true
}

// calculateImageCellSize returns the terminal cells an image of the given pixel
// size occupies when it is scaled into maxWidthCells x maxHeightCells
// (pi-tui calculateImageCellSize). Small images are never upscaled past their
// natural pixel size; optimizeAspectRatio nudges the Kitty cell count to the
// less distorted of the two neighbouring counts.
func calculateImageCellSize(widthPx, heightPx, maxWidthCells, maxHeightCells int, cell ImageCellSize, optimizeAspectRatio bool) (int, int) {
	maxWidth := maxWidthCells
	if maxWidth < 1 {
		maxWidth = 1
	}
	imageWidth := widthPx
	if imageWidth < 1 {
		imageWidth = 1
	}
	imageHeight := heightPx
	if imageHeight < 1 {
		imageHeight = 1
	}
	if cell.WidthPx <= 0 || cell.HeightPx <= 0 {
		cell = defaultImageCellSize
	}
	widthScale := float64(maxWidth*cell.WidthPx) / float64(imageWidth)
	heightScale := widthScale
	if maxHeightCells > 0 {
		heightScale = float64(maxHeightCells*cell.HeightPx) / float64(imageHeight)
	}
	scale := widthScale
	if heightScale < scale {
		scale = heightScale
	}
	if scale > 1 {
		scale = 1
	}
	scaledWidthPx := float64(imageWidth) * scale
	scaledHeightPx := float64(imageHeight) * scale
	columns := int((scaledWidthPx + float64(cell.WidthPx) - 1) / float64(cell.WidthPx))
	if columns < 1 {
		columns = 1
	}
	if columns > maxWidth {
		columns = maxWidth
	}
	rows := int((scaledHeightPx + float64(cell.HeightPx) - 1) / float64(cell.HeightPx))
	if rows < 1 {
		rows = 1
	}
	if maxHeightCells > 0 && rows > maxHeightCells {
		rows = maxHeightCells
	}
	if !optimizeAspectRatio {
		return columns, rows
	}
	if widthScale <= heightScale {
		idealRows := (float64(columns) * float64(cell.WidthPx) * float64(imageHeight)) / (float64(imageWidth) * float64(cell.HeightPx))
		rows = chooseLessDistortedCellCount(rows, idealRows)
	} else {
		idealColumns := (float64(rows) * float64(cell.HeightPx) * float64(imageWidth)) / (float64(imageHeight) * float64(cell.WidthPx))
		columns = chooseLessDistortedCellCount(columns, idealColumns)
	}
	return columns, rows
}

// chooseLessDistortedCellCount picks the count whose aspect distortion is
// smaller (pi-tui chooseLessDistortedCellCount).
func chooseLessDistortedCellCount(upperCount int, idealCount float64) int {
	if upperCount <= 1 || idealCount <= 0 {
		return upperCount
	}
	lowerCount := upperCount - 1
	if lowerCount < 1 {
		return upperCount
	}
	upperDistortion := maxFloat(float64(upperCount)/idealCount, idealCount/float64(upperCount))
	lowerDistortion := maxFloat(float64(lowerCount)/idealCount, idealCount/float64(lowerCount))
	if lowerDistortion < upperDistortion {
		return lowerCount
	}
	return upperCount
}

// maxFloat returns the larger of two floats.
func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// decodeImageDimensions returns the pixel size of base64-encoded image data for
// the supported MIME types (pi-tui getImageDimensions).
func decodeImageDimensions(data, mediaType string) (int, int, bool) {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return 0, 0, false
	}
	return imageDimensionsFromBytes(raw, mediaType)
}

// imageDimensionsFromBytes returns the pixel size of already-decoded image
// bytes for the supported MIME types.
func imageDimensionsFromBytes(raw []byte, mediaType string) (int, int, bool) {
	switch mediaType {
	case "image/png":
		if len(raw) < 24 || raw[0] != 0x89 || raw[1] != 'P' || raw[2] != 'N' || raw[3] != 'G' {
			return 0, 0, false
		}
		w := int(raw[16])<<24 | int(raw[17])<<16 | int(raw[18])<<8 | int(raw[19])
		h := int(raw[20])<<24 | int(raw[21])<<16 | int(raw[22])<<8 | int(raw[23])
		if w <= 0 || h <= 0 {
			return 0, 0, false
		}
		return w, h, true
	case "image/jpeg":
		if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
			return 0, 0, false
		}
		for offset := 2; offset+9 < len(raw); {
			if raw[offset] != 0xff {
				offset++
				continue
			}
			marker := raw[offset+1]
			if marker >= 0xc0 && marker <= 0xc2 {
				h := int(raw[offset+5])<<8 | int(raw[offset+6])
				w := int(raw[offset+7])<<8 | int(raw[offset+8])
				if w <= 0 || h <= 0 {
					return 0, 0, false
				}
				return w, h, true
			}
			if offset+3 >= len(raw) {
				return 0, 0, false
			}
			length := int(raw[offset+2])<<8 | int(raw[offset+3])
			if length < 2 {
				return 0, 0, false
			}
			offset += 2 + length
		}
		return 0, 0, false
	case "image/gif":
		if len(raw) < 10 {
			return 0, 0, false
		}
		sig := string(raw[0:6])
		if sig != "GIF87a" && sig != "GIF89a" {
			return 0, 0, false
		}
		w := int(raw[6]) | int(raw[7])<<8
		h := int(raw[8]) | int(raw[9])<<8
		if w <= 0 || h <= 0 {
			return 0, 0, false
		}
		return w, h, true
	case "image/webp":
		if len(raw) < 30 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WEBP" {
			return 0, 0, false
		}
		switch string(raw[12:16]) {
		case "VP8 ":
			w := (int(raw[26]) | int(raw[27])<<8) & 0x3fff
			h := (int(raw[28]) | int(raw[29])<<8) & 0x3fff
			if w <= 0 || h <= 0 {
				return 0, 0, false
			}
			return w, h, true
		case "VP8L":
			if len(raw) < 25 {
				return 0, 0, false
			}
			bits := uint32(raw[21]) | uint32(raw[22])<<8 | uint32(raw[23])<<16 | uint32(raw[24])<<24
			return int(bits&0x3fff) + 1, int((bits>>14)&0x3fff) + 1, true
		case "VP8X":
			w := int(raw[24]) | int(raw[25])<<8 | int(raw[26])<<16
			h := int(raw[27]) | int(raw[28])<<8 | int(raw[29])<<16
			return w + 1, h + 1, true
		}
		return 0, 0, false
	}
	return 0, 0, false
}

// imageIDFor derives a stable Kitty image id from the base64 payload so the
// same image keeps one id across re-renders and re-encodes (Kitty allocates
// random ids for the same reason: they must not collide across images).
func imageIDFor(data string) int {
	const (
		offset64 = 1469598103934665603
		prime64  = 1099511628211
	)
	hash := uint64(offset64)
	for i := 0; i < len(data); i++ {
		hash ^= uint64(data[i])
		hash *= prime64
	}
	id := int(hash % 0x7ffffffe)
	return id + 1
}

// encodeKittyImage builds a Kitty graphics transmission+placement escape for
// base64 PNG data: a=T (transmit and display), f=100 (PNG), q=2 (quiet),
// C=1 (do not move the cursor), c/r (placement size in cells) and i (image id).
// Payloads larger than one chunk are split with m=1 and closed with m=0.
func encodeKittyImage(data string, columns, rows, imageID int) string {
	params := "a=T,f=100,q=2,C=1"
	if columns > 0 {
		params += ",c=" + strconv.Itoa(columns)
	}
	if rows > 0 {
		params += ",r=" + strconv.Itoa(rows)
	}
	if imageID > 0 {
		params += ",i=" + strconv.Itoa(imageID)
	}
	if len(data) <= kittyImageChunkSize {
		return kittyImagePrefix + params + ";" + data + "\x1b\\"
	}
	var b strings.Builder
	for offset := 0; offset < len(data); offset += kittyImageChunkSize {
		end := offset + kittyImageChunkSize
		if end > len(data) {
			end = len(data)
		}
		chunk := data[offset:end]
		last := end >= len(data)
		switch {
		case offset == 0:
			b.WriteString(kittyImagePrefix + params + ",m=1;" + chunk + "\x1b\\")
		case last:
			b.WriteString(kittyImagePrefix + "m=0;" + chunk + "\x1b\\")
		default:
			b.WriteString(kittyImagePrefix + "m=1;" + chunk + "\x1b\\")
		}
	}
	return b.String()
}

// encodeITerm2Image builds an iTerm2 inline image escape: inline=1, the decoded
// payload size, the width in cells with height=auto (aspect preserved) and the
// base64 payload, terminated by BEL.
func encodeITerm2Image(data string, columns int) string {
	size := base64DecodedLen(data)
	params := []string{"inline=1", "size=" + strconv.Itoa(size)}
	if columns > 0 {
		params = append(params, "width="+strconv.Itoa(columns), "height=auto")
	}
	return iterm2ImagePrefix + strings.Join(params, ";") + ":" + data + "\x07"
}

// base64DecodedLen returns the decoded byte length of a base64 string.
func base64DecodedLen(data string) int {
	n := len(data) / 4 * 3
	switch {
	case strings.HasSuffix(data, "=="):
		n -= 2
	case strings.HasSuffix(data, "="):
		n--
	}
	return n
}

// isTerminalImageRow reports whether a rendered row carries an inline image
// escape (Kitty graphics or iTerm2 inline image).
func isTerminalImageRow(row string) bool {
	return strings.Contains(row, kittyImagePrefix) || strings.Contains(row, iterm2ImagePrefix)
}

// isKittyImageRow reports whether a rendered row carries a Kitty graphics
// escape.
func isKittyImageRow(row string) bool {
	return strings.Contains(row, kittyImagePrefix)
}

// kittyRowControls returns the parameter block of the first Kitty graphics
// chunk in a row, together with the offset just past its ';' separator.
func kittyRowControls(row string) (string, int) {
	start := strings.Index(row, kittyImagePrefix)
	if start < 0 {
		return "", -1
	}
	from := start + len(kittyImagePrefix)
	end := strings.IndexByte(row[from:], ';')
	if end < 0 {
		return "", -1
	}
	return row[from : from+end], from + end + 1
}

// kittyControlValue returns one comma-separated control value of a Kitty
// parameter block (0 when absent or not numeric).
func kittyControlValue(controls, key string) int {
	for _, part := range strings.Split(controls, ",") {
		name, value, ok := strings.Cut(part, "=")
		if !ok || name != key {
			continue
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return 0
		}
		return n
	}
	return 0
}

// kittyControlsWith replaces or appends the given Kitty controls.
func kittyControlsWith(controls string, updates [][2]string) string {
	drop := make(map[string]bool, len(updates))
	for _, kv := range updates {
		drop[kv[0]] = true
	}
	parts := make([]string, 0, 8)
	for _, part := range strings.Split(controls, ",") {
		if part == "" {
			continue
		}
		name, _, _ := strings.Cut(part, "=")
		if drop[name] {
			continue
		}
		parts = append(parts, part)
	}
	for _, kv := range updates {
		parts = append(parts, kv[0]+"="+kv[1])
	}
	return strings.Join(parts, ",")
}

// terminalImageRowSpan returns the number of screen rows an image row draws
// over: Kitty placements extend downward from their row, iTerm2 images move
// the cursor up first and end at their row.
func terminalImageRowSpan(row string) int {
	if isKittyImageRow(row) {
		controls, _ := kittyRowControls(row)
		if rows := kittyControlValue(controls, "r"); rows > 0 {
			return rows
		}
		return 1
	}
	if !strings.Contains(row, iterm2ImagePrefix) {
		return 0
	}
	prefix, _, ok := strings.Cut(row, iterm2ImagePrefix)
	if !ok || !strings.HasPrefix(prefix, "\x1b[") || !strings.HasSuffix(prefix, "A") {
		return 1
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(prefix, "\x1b["), "A"))
	if err != nil || n < 0 {
		return 1
	}
	return n + 1
}

// imageMeta is the pixel geometry of one transmitted Kitty image; it lets a
// partially visible placement be cropped without re-decoding the payload.
type imageMeta struct {
	// WidthPx is the source image width in pixels.
	WidthPx int

	// HeightPx is the source image height in pixels.
	HeightPx int

	// Columns is the placement width in terminal cells.
	Columns int

	// Rows is the placement height in terminal cells.
	Rows int
}

var (
	// imageMetaMu guards imageMetas.
	imageMetaMu sync.Mutex

	// imageMetas maps a Kitty image id to its pixel geometry.
	imageMetas = map[int]imageMeta{}
)

// registerImageMeta records the geometry of a Kitty image id, dropping the
// whole table when it grows past maxKittyImageMetaEntries (the next encode
// registers the geometry again).
func registerImageMeta(id int, meta imageMeta) {
	if id <= 0 {
		return
	}
	imageMetaMu.Lock()
	defer imageMetaMu.Unlock()
	if len(imageMetas) >= maxKittyImageMetaEntries {
		if _, ok := imageMetas[id]; !ok {
			imageMetas = map[int]imageMeta{}
		}
	}
	imageMetas[id] = meta
}

// lookupImageMeta returns the recorded geometry of a Kitty image id.
func lookupImageMeta(id int) (imageMeta, bool) {
	if id <= 0 {
		return imageMeta{}, false
	}
	imageMetaMu.Lock()
	defer imageMetaMu.Unlock()
	meta, ok := imageMetas[id]
	return meta, ok
}

// clipKittyImageRow crops a Kitty graphics row to the visible part of its
// placement: hiddenRows rows are cut from the top and visibleRows rows stay on
// screen. The source rectangle shrinks proportionally (y=<px>, h=<px>) and the
// placement row count is reduced, so a partially scrolled image neither draws
// over the rows below the transcript viewport nor leaves stale pixels on screen
// (pi-tui cropKittyImageLine).
func clipKittyImageRow(row string, hiddenRows, visibleRows int) string {
	if !isKittyImageRow(row) || hiddenRows < 0 || visibleRows <= 0 {
		return row
	}
	controls, payload := kittyRowControls(row)
	if payload < 0 {
		return row
	}
	total := kittyControlValue(controls, "r")
	if total <= 0 || (hiddenRows == 0 && visibleRows >= total) {
		return row
	}
	if hiddenRows >= total {
		return row
	}
	if visibleRows > total-hiddenRows {
		visibleRows = total - hiddenRows
	}
	meta, ok := lookupImageMeta(kittyControlValue(controls, "i"))
	if !ok || meta.HeightPx <= 0 {
		return row
	}
	sourceY := meta.HeightPx * hiddenRows / total
	sourceEnd := (meta.HeightPx*(hiddenRows+visibleRows) + total - 1) / total
	if sourceEnd > meta.HeightPx {
		sourceEnd = meta.HeightPx
	}
	sourceHeight := sourceEnd - sourceY
	if sourceHeight < 1 {
		sourceHeight = 1
	}
	updated := kittyControlsWith(controls, [][2]string{
		{"y", strconv.Itoa(sourceY)},
		{"h", strconv.Itoa(sourceHeight)},
		{"r", strconv.Itoa(visibleRows)},
	})
	return kittyImagePrefix + updated + row[payload-1:]
}

// imageEscapeKey identifies one cached inline image escape.
type imageEscapeKey struct {
	// id is the image id derived from the payload.
	id int

	// width is the transcript width the placement was scaled for.
	width int

	// columns and rows are the placement size in terminal cells.
	columns int

	// rows is the placement height in terminal cells.
	rows int

	// proto is the inline image protocol.
	proto ImageProtocol
}

// transcriptImage is one inline image attachment displayed in the transcript.
type transcriptImage struct {
	// Data is base64-encoded image bytes (bounded by llm.MaxImageBytes).
	Data string

	// MediaType is the image MIME type (for example "image/png").
	MediaType string

	// WidthPx and HeightPx are the decoded image dimensions in pixels.
	WidthPx int

	// HeightPx is the decoded image height in pixels.
	HeightPx int

	// Alt is the markdown image alt text (or source) used by the text
	// fallback label; empty for user prompt image attachments.
	Alt string

	// FullWidth uses the available transcript width as the upper bound for an explicit preview.
	FullWidth bool
}

// fallbackLabel is the text label shown when inline images are unavailable.
func (img *transcriptImage) fallbackLabel() string {
	if alt := strings.TrimSpace(img.Alt); alt != "" {
		return "[image: " + alt + "]"
	}
	mime := img.MediaType
	if mime == "" {
		mime = "image"
	}
	return "[image " + mime + "]"
}

// inlineImageProtocol resolves the session inline image protocol from the
// configuration, the terminal environment and the active Kitty graphics
// query reply (SPEC-T §5.12, D-148, D-234).
func (s *session) inlineImageProtocol() ImageProtocol {
	if s == nil || !s.rawMode {
		return ImageProtocolNone
	}
	// terminal.showImages and the legacy top-level showImages are both
	// pi-compatible aliases; either one set to false disables inline images.
	show := s.cfg.Terminal.ShowImages && s.cfg.ShowImages
	if proto := detectImageProtocol(imageEnv, s.cfg.Terminal.Images, show); proto != ImageProtocolNone {
		return proto
	}
	if !show || strings.EqualFold(strings.TrimSpace(s.cfg.Terminal.Images), "false") {
		return ImageProtocolNone
	}
	// Active probe: the startup Kitty graphics query (a=q) answered OK even
	// though the environment names no known graphics terminal (cterm, ...).
	if s.imageProbeKitty && !imagesEnvBlocked(imageEnv) {
		return ImageProtocolKitty
	}
	return ImageProtocolNone
}

// imageProbeAllowed reports whether the startup capability query should carry
// the Kitty graphics probe: only when the environment matrix names no
// protocol and neither configuration nor tmux/screen rule graphics out.
func (s *session) imageProbeAllowed() bool {
	if s == nil || !s.rawMode || !s.cfg.Terminal.ShowImages || !s.cfg.ShowImages {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(s.cfg.Terminal.Images)) {
	case "false", "kitty", "iterm2":
		return false
	}
	if imagesEnvBlocked(imageEnv) {
		return false
	}
	return detectImageProtocolFromEnv(imageEnv) == ImageProtocolNone
}

// inlineImageWidthCells is the configured inline image width in terminal cells
// (terminal.image-width-cells). Zero means the full available transcript width;
// positive values are clamped to a sane range.
func (s *session) inlineImageWidthCells() int {
	n := s.cfg.Terminal.ImageWidthCells
	if n <= 0 {
		return 0
	}
	if n > maxInlineImageWidthCells {
		n = maxInlineImageWidthCells
	}
	return n
}

// inlineImageCellSize returns the terminal cell geometry used to scale images.
func (s *session) inlineImageCellSize() ImageCellSize {
	if s.imageCell.WidthPx > 0 && s.imageCell.HeightPx > 0 {
		return s.imageCell
	}
	return defaultImageCellSize
}

// imageGraphicsRows returns the terminal graphics rows of one inline image at
// the given transcript width. ok is false when the terminal cannot display
// inline images (unsupported terminal, tmux/screen, protocol disabled or
// unknown image geometry) so the caller keeps the [image <mime>] text label.
func (s *session) imageGraphicsRows(img *transcriptImage, width int) ([]string, bool) {
	if s == nil || img == nil || img.Data == "" {
		return nil, false
	}
	proto := s.inlineImageProtocol()
	if proto == ImageProtocolNone {
		return nil, false
	}
	// Kitty transmits PNG only and iTerm2 inline images accept PNG/JPEG/GIF;
	// without an image transcoder other formats keep the text label.
	if proto == ImageProtocolKitty && img.MediaType != "image/png" {
		return nil, false
	}
	if proto == ImageProtocolITerm2 {
		switch img.MediaType {
		case "image/png", "image/jpeg", "image/gif":
		default:
			return nil, false
		}
	}
	if img.WidthPx <= 0 || img.HeightPx <= 0 {
		return nil, false
	}
	if base64DecodedLen(img.Data) > llm.MaxImageBytes {
		return nil, false
	}
	maxWidth := s.inlineImageWidthCells()
	if img.FullWidth || maxWidth == 0 {
		maxWidth = width
	} else if width > inlineImageWidthMargin && width-inlineImageWidthMargin < maxWidth {
		maxWidth = width - inlineImageWidthMargin
	}
	if maxWidth < 1 {
		maxWidth = 1
	}
	cell := s.inlineImageCellSize()
	// Reserve at most a square-ish block: the cell count that keeps the image
	// from growing taller than maxWidth cells are wide (pi-tui Image.render).
	maxHeight := (maxWidth*cell.WidthPx + cell.HeightPx - 1) / cell.HeightPx
	if maxHeight < 1 {
		maxHeight = 1
	}
	columns, rows := calculateImageCellSize(img.WidthPx, img.HeightPx, maxWidth, maxHeight, cell, proto == ImageProtocolKitty)
	if columns < 1 || rows < 1 {
		return nil, false
	}
	imageID := imageIDFor(img.Data)
	key := imageEscapeKey{id: imageID, width: width, columns: columns, rows: rows, proto: proto}
	escape, ok := s.imageEscapes[key]
	if !ok {
		switch proto {
		case ImageProtocolKitty:
			registerImageMeta(imageID, imageMeta{WidthPx: img.WidthPx, HeightPx: img.HeightPx, Columns: columns, Rows: rows})
			escape = encodeKittyImage(img.Data, columns, rows, imageID)
		case ImageProtocolITerm2:
			escape = encodeITerm2Image(img.Data, columns)
		}
		if s.imageEscapes == nil || len(s.imageEscapes) >= maxImageEscapeCacheEntries {
			s.imageEscapes = map[imageEscapeKey]string{}
		}
		s.imageEscapes[key] = escape
	}
	out := make([]string, rows)
	if proto == ImageProtocolKitty {
		// Kitty places the image at the escape row and extends downward, so the
		// remaining rows stay blank (cursor accounting only).
		out[0] = escape
	} else {
		// iTerm2 draws upward from its row: reserve rows first, move the cursor
		// back up and emit the image on the last reserved row.
		if rows > 1 {
			out[rows-1] = "\x1b[" + strconv.Itoa(rows-1) + "A" + escape
		} else {
			out[0] = escape
		}
	}
	return out, true
}

// frameImageBlock is one inline image placement inside a rendered frame.
type frameImageBlock struct {
	// First and Last are the 0-based screen rows the placement covers.
	First int

	// Last is the last covered screen row.
	Last int

	// Anchor is the row carrying the escape sequence.
	Anchor int

	// Line is the escape sequence to send (cropped when clipped).
	Line string

	// Kitty reports a Kitty graphics placement, which is drawn after every
	// text row so no clear or text write intersects the image.
	Kitty bool
}

// frameImageLayout collects the inline image placements of one frame. The
// transcript rows on screen are outRows[0:transcriptRows], a window that
// starts at line start of the full transcript rows: Kitty placements extending
// past the viewport are cropped to the visible rows, placements whose top
// scrolled out are re-anchored at the top of the window with their hidden rows
// cropped away, and iTerm2 placements that would start above the screen are
// dropped (their rows stay blank instead of drawing over the header).
func frameImageLayout(rows []string, outRows []string, start, transcriptRows int) []frameImageBlock {
	var blocks []frameImageBlock
	for i, row := range outRows {
		if !isTerminalImageRow(row) {
			continue
		}
		span := terminalImageRowSpan(row)
		if span < 1 {
			span = 1
		}
		if isKittyImageRow(row) {
			line := row
			if transcriptRows > 0 && i+span > transcriptRows {
				keep := transcriptRows - i
				if keep < 1 {
					blocks = append(blocks, frameImageBlock{First: i, Last: i, Anchor: i, Kitty: true})
					continue
				}
				line = clipKittyImageRow(row, 0, keep)
				span = keep
			}
			blocks = append(blocks, frameImageBlock{First: i, Last: i + span - 1, Anchor: i, Line: line, Kitty: true})
			continue
		}
		if i-(span-1) < 0 {
			blocks = append(blocks, frameImageBlock{First: i, Last: i, Anchor: i})
			continue
		}
		blocks = append(blocks, frameImageBlock{First: i - (span - 1), Last: i, Anchor: i, Line: row})
	}
	// A Kitty placement whose anchor scrolled above the window still covers
	// the first screen rows: re-anchor it at row 0 with the hidden rows cropped.
	if start > 0 && transcriptRows > 0 {
		lowest := start - maxImageScanRows
		if lowest < 0 {
			lowest = 0
		}
		for idx := start - 1; idx >= lowest; idx-- {
			if idx >= len(rows) {
				continue
			}
			row := rows[idx]
			if !isKittyImageRow(row) {
				continue
			}
			span := terminalImageRowSpan(row)
			if span <= 0 || idx+span-1 < start {
				continue
			}
			hidden := start - idx
			visible := span - hidden
			if visible > transcriptRows {
				visible = transcriptRows
			}
			if visible < 1 {
				break
			}
			blocks = append(blocks, frameImageBlock{
				First:  0,
				Last:   visible - 1,
				Anchor: 0,
				Line:   clipKittyImageRow(row, hidden, visible),
				Kitty:  true,
			})
			break
		}
	}
	return blocks
}

// kittyImageBlocks returns the Kitty placements of a frame in screen order.
func kittyImageBlocks(blocks []frameImageBlock) []frameImageBlock {
	out := make([]frameImageBlock, 0, len(blocks))
	for _, blk := range blocks {
		if blk.Kitty {
			out = append(out, blk)
		}
	}
	return out
}

// frameImageBlocksEqual reports whether two placement layouts are identical, so
// an unchanged frame never re-sends an image.
func frameImageBlocksEqual(a, b []frameImageBlock) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// frameImageRedraw reports whether any covered row of a placement changed in
// this frame, so the placement has to be sent again.
func frameImageRedraw(blk frameImageBlock, changed []bool) bool {
	for row := blk.First; row <= blk.Last; row++ {
		if row >= 0 && row < len(changed) && changed[row] {
			return true
		}
	}
	return false
}

// frameImageSuppressed reports whether a screen row belongs to an inline image
// placement and must only be cleared: Kitty rows (anchor included) and the rows
// an iTerm2 placement covers above its anchor carry no text, while the iTerm2
// anchor row itself holds the escape and is written as a normal row.
func frameImageSuppressed(blocks []frameImageBlock, row int) bool {
	for _, blk := range blocks {
		if row < blk.First || row > blk.Last {
			continue
		}
		if !blk.Kitty && row == blk.Anchor {
			return false
		}
		return true
	}
	return false
}

// blankKittyImageRows returns the rows to write on a full redraw: Kitty anchor
// rows are blanked because the placements are sent after every text row.
func blankKittyImageRows(outRows []string, blocks []frameImageBlock) []string {
	lines := append([]string(nil), outRows...)
	for _, blk := range kittyImageBlocks(blocks) {
		if blk.Anchor >= 0 && blk.Anchor < len(lines) {
			lines[blk.Anchor] = ""
		}
	}
	return lines
}

// --- Markdown images (SPEC-T §5.12, D-234) ---------------------------------

// markdownImageMarkerPrefix starts the verbatim marker line the transcript
// markdown image callback emits; the NUL byte cannot come from sanitized
// markdown text, so the marker is unambiguous and never reaches the terminal.
const markdownImageMarkerPrefix = "\x00weimg:"

// markdownImageMarker encodes a markdown image reference into the marker line
// returned by the Style.Image callback.
func markdownImageMarker(src, alt string) string {
	return markdownImageMarkerPrefix + hex.EncodeToString([]byte(src)) + ":" + hex.EncodeToString([]byte(alt)) + "\x00"
}

// parseMarkdownImageMarker decodes a marker line; ok is false for any other
// line.
func parseMarkdownImageMarker(line string) (src, alt string, ok bool) {
	if !strings.HasPrefix(line, markdownImageMarkerPrefix) || !strings.HasSuffix(line, "\x00") {
		return "", "", false
	}
	rest := strings.TrimSuffix(strings.TrimPrefix(line, markdownImageMarkerPrefix), "\x00")
	srcHex, altHex, found := strings.Cut(rest, ":")
	if !found {
		return "", "", false
	}
	srcBytes, err := hex.DecodeString(srcHex)
	if err != nil {
		return "", "", false
	}
	altBytes, err := hex.DecodeString(altHex)
	if err != nil {
		return "", "", false
	}
	return string(srcBytes), string(altBytes), true
}

// markdownImageStyle builds the transcript markdown style with the image
// callback: standalone ![alt](src) lines become marker rows that
// markdownImageRows resolves into inline image rows.
func (s *session) markdownImageStyle(group string, width int) markdown.Style {
	style := s.markdownStyle(group, width)
	style.Image = func(alt, src string) ([]string, bool) {
		return []string{markdownImageMarker(src, alt)}, true
	}
	return style
}

// markdownImageFallbackLabel returns the text label of a markdown image that
// cannot be displayed: "[image: <alt>]" (or the source when alt is empty).
func markdownImageFallbackLabel(src, alt string) string {
	label := strings.TrimSpace(alt)
	if label == "" {
		label = strings.TrimSpace(src)
	}
	if label == "" {
		return "[image]"
	}
	return "[image: " + label + "]"
}

// markdownImageRows turns marker rows emitted by markdownImageStyle into
// inline image view rows; an unresolvable source becomes the text fallback
// label. Other lines keep the base row fields with the line as their text.
func (s *session) markdownImageRows(lines []string, base viewRow) []viewRow {
	rows := make([]viewRow, 0, len(lines))
	for _, line := range lines {
		row := base
		if src, alt, ok := parseMarkdownImageMarker(line); ok {
			if img := s.resolveMarkdownImage(src, alt); img != nil {
				row.image = img
				row.text = img.fallbackLabel()
			} else {
				row.text = markdownImageFallbackLabel(src, alt)
				row = s.remoteImageRow(row, src, alt)
			}
			rows = append(rows, row)
			continue
		}
		row.text = line
		rows = append(rows, row)
	}
	return rows
}

// applyMarkdownImageRows resolves marker rows produced for pre-rendered
// element lines (user prompts) into inline image rows.
func (s *session) applyMarkdownImageRows(rows []viewRow) []viewRow {
	for i := range rows {
		if rows[i].image != nil {
			continue
		}
		src, alt, ok := parseMarkdownImageMarker(rows[i].text)
		if !ok {
			continue
		}
		if img := s.resolveMarkdownImage(src, alt); img != nil {
			rows[i].image = img
			rows[i].text = img.fallbackLabel()
		} else {
			rows[i].text = markdownImageFallbackLabel(src, alt)
			rows[i] = s.remoteImageRow(rows[i], src, alt)
		}
	}
	return rows
}

// hasMarkdownImageLine reports whether any markdown line is a standalone
// image, so the prompt re-renders through the full markdown path.
func hasMarkdownImageLine(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		if markdown.IsImageLine(line) {
			return true
		}
	}
	return false
}

// sessionWorkDir returns the current session working directory.
func (s *session) sessionWorkDir() string {
	if s == nil {
		return ""
	}
	return s.opts.WorkDir
}

// resolveMarkdownImage loads one markdown image source into a transcript
// image. Supported sources: local files (absolute, ~/..., relative to the
// session working directory), file:// URLs and data:image/<mime>;base64 URIs
// bounded by llm.MaxImageBytes. Remote URLs are never fetched.
func (s *session) resolveMarkdownImage(src, alt string) *transcriptImage {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil
	}
	label := strings.TrimSpace(alt)
	if label == "" {
		label = src
	}
	var raw []byte
	switch {
	case strings.HasPrefix(src, "data:"):
		comma := strings.IndexByte(src, ',')
		if comma < 0 {
			return nil
		}
		meta := src[len("data:"):comma]
		parts := strings.Split(meta, ";")
		if len(parts) < 2 || !strings.EqualFold(strings.TrimSpace(parts[len(parts)-1]), "base64") {
			return nil
		}
		payload := src[comma+1:]
		if len(payload) > base64.StdEncoding.EncodedLen(llm.MaxImageBytes) {
			return nil
		}
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil || len(decoded) == 0 || len(decoded) > llm.MaxImageBytes {
			return nil
		}
		raw = decoded
	case strings.Contains(src, "://") || strings.HasPrefix(src, "//"):
		u, err := url.Parse(src)
		if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
			return nil
		}
		raw = readMarkdownImageFile(s.sessionWorkDir(), u.Path)
	default:
		raw = readMarkdownImageFile(s.sessionWorkDir(), src)
	}
	if len(raw) == 0 {
		return nil
	}
	mime := imageMimeFromBytes(raw)
	if mime == "" {
		return nil
	}
	width, height, ok := imageDimensionsFromBytes(raw, mime)
	if !ok {
		return nil
	}
	return &transcriptImage{
		Data:      base64.StdEncoding.EncodeToString(raw),
		MediaType: mime,
		WidthPx:   width,
		HeightPx:  height,
		Alt:       label,
	}
}

// imageMimeFromBytes detects the image MIME type by its magic bytes.
func imageMimeFromBytes(raw []byte) string {
	switch {
	case len(raw) >= 8 && string(raw[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(raw) >= 3 && raw[0] == 0xff && raw[1] == 0xd8 && raw[2] == 0xff:
		return "image/jpeg"
	case len(raw) >= 6 && (string(raw[:6]) == "GIF87a" || string(raw[:6]) == "GIF89a"):
		return "image/gif"
	case len(raw) >= 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// readMarkdownImageFile reads a local markdown image source within
// llm.MaxImageBytes; relative paths resolve against workDir and a leading
// ~/ expands to the user home directory.
func readMarkdownImageFile(workDir, path string) []byte {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return nil
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	if !filepath.IsAbs(path) {
		if workDir != "" {
			path = filepath.Join(workDir, path)
		} else if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	// #nosec G304 -- markdown image path is validated and size-limited by readMarkdownImageFile
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > llm.MaxImageBytes {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, llm.MaxImageBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > llm.MaxImageBytes {
		return nil
	}
	return raw
}

// annotateTranscriptImage fills the decoded geometry of an image attachment.
func annotateTranscriptImage(img *transcriptImage) *transcriptImage {
	if img == nil {
		return nil
	}
	if img.WidthPx <= 0 || img.HeightPx <= 0 {
		if w, h, ok := decodeImageDimensions(img.Data, img.MediaType); ok {
			img.WidthPx, img.HeightPx = w, h
		}
	}
	return img
}

// EOF: "terminal_image.go"
