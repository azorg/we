// File: "web.go"

package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// WebSearchToolName is the built-in web search tool name.
	WebSearchToolName = "web_search"

	// WebFetchToolName is the built-in web fetch tool name.
	WebFetchToolName = "web_fetch"

	// defaultWebTimeout is the default timeout for one web request.
	defaultWebTimeout = 15 * time.Second

	// defaultWebMaxResults and maxWebResults bound web_search output.
	defaultWebMaxResults = 5
	maxWebResults        = 10

	// defaultWebFetchChars and maxWebFetchChars bound web_fetch output.
	defaultWebFetchChars = 8000
	maxWebFetchChars     = 50000

	// maxWebResponseBytes bounds a fetched response body before parsing.
	maxWebResponseBytes = 2 * 1024 * 1024

	// maxWebRedirects bounds redirect chains for web_fetch.
	maxWebRedirects = 10

	// webUserAgent identifies we web requests.
	webUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36 we-web/1.0"
)

// OptionalBuiltinNames lists built-in tools that are registered but inactive
// by default until explicitly enabled (for example via /web on or --tools).
func OptionalBuiltinNames() []string {
	return []string{WebSearchToolName, WebFetchToolName}
}

// WithWebTransport attaches an HTTP transport (for example a configured proxy
// transport) for web tools. Nil keeps http.DefaultTransport.
func WithWebTransport(ctx context.Context, rt http.RoundTripper) context.Context {
	if ctx == nil || rt == nil {
		return ctx
	}
	return context.WithValue(ctx, webTransportKey{}, rt)
}

type webTransportKey struct{}

// WithWebTools marks whether built-in web tools are enabled for this call/session.
func WithWebTools(ctx context.Context, enabled bool) context.Context {
	if ctx == nil {
		return ctx
	}
	return context.WithValue(ctx, webToolsEnabledKey{}, enabled)
}

type webToolsEnabledKey struct{}

// WebToolsEnabled reports whether built-in web tools are enabled in ctx. A
// mutable switch carried by ctx (WithWebToolsSwitch) wins over the static
// WithWebTools value.
func WebToolsEnabled(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	if sw, ok := ctx.Value(webToolsSwitchKey{}).(*WebToolsSwitch); ok && sw != nil {
		return sw.Enabled()
	}
	v, _ := ctx.Value(webToolsEnabledKey{}).(bool)
	return v
}

// WebToolsSwitch is a thread-safe web-tools switch shared between the command
// loop (/web on|off) and a run in flight: the tool set of every model step is
// evaluated from it, so a toggle applies to the current run immediately.
type WebToolsSwitch struct {
	enabled atomic.Bool
}

// NewWebToolsSwitch returns a switch with the given initial state.
func NewWebToolsSwitch(enabled bool) *WebToolsSwitch {
	sw := &WebToolsSwitch{}
	sw.enabled.Store(enabled)
	return sw
}

// Enabled reports the current switch state; safe for concurrent use.
func (s *WebToolsSwitch) Enabled() bool {
	return s != nil && s.enabled.Load()
}

// Set updates the switch state; safe for concurrent use.
func (s *WebToolsSwitch) Set(enabled bool) {
	if s == nil {
		return
	}
	s.enabled.Store(enabled)
}

// WithWebToolsSwitch attaches a mutable web-tools switch to ctx.
func WithWebToolsSwitch(ctx context.Context, sw *WebToolsSwitch) context.Context {
	if ctx == nil || sw == nil {
		return ctx
	}
	return context.WithValue(ctx, webToolsSwitchKey{}, sw)
}

// WebToolsSwitchFrom returns the mutable web-tools switch carried by ctx, or
// nil when the caller only passed a static WithWebTools value.
func WebToolsSwitchFrom(ctx context.Context) *WebToolsSwitch {
	if ctx == nil {
		return nil
	}
	sw, _ := ctx.Value(webToolsSwitchKey{}).(*WebToolsSwitch)
	return sw
}

type webToolsSwitchKey struct{}

// WithWebAllowPrivate permits private/local web_fetch targets for this call.
// By default private, loopback and metadata addresses are refused (SSRF).
func WithWebAllowPrivate(ctx context.Context, allow bool) context.Context {
	if ctx == nil {
		return ctx
	}
	return context.WithValue(ctx, webAllowPrivateKey{}, allow)
}

type webAllowPrivateKey struct{}

type webSearchInput struct {
	Query      string `json:"query"`
	MaxResults int    `json:"max_results"`
}

type webFetchInput struct {
	URL      string `json:"url"`
	MaxChars int    `json:"max_chars"`
}

type webSearchHit struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

type webFetchPage struct {
	URL         string
	Status      int
	ContentType string
	Title       string
	Text        string
	Truncated   bool
}

func registerWebTools(r *Registry) {
	r.Register(Tool{
		Name: WebSearchToolName,
		Description: "Search the web and return titles, URLs and snippets. " +
			"Use it for documentation, releases, error messages and best practices " +
			"that are not in the local repository.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Search query."},
				"max_results": map[string]any{
					"type":        "integer",
					"minimum":     1,
					"maximum":     maxWebResults,
					"description": "How many results to return (default 5).",
				},
			},
			"required": []any{"query"},
		},
		Handler: handleWebSearch,
	})
	r.Register(Tool{
		Name: WebFetchToolName,
		Description: "Fetch an http(s) URL and return its readable text (HTML is stripped). " +
			"Only text content; private/local addresses are refused by default.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{"type": "string", "description": "Absolute http(s) URL."},
				"max_chars": map[string]any{
					"type":        "integer",
					"minimum":     500,
					"maximum":     maxWebFetchChars,
					"description": "Truncate the text to this many characters (default 8000).",
				},
			},
			"required": []any{"url"},
		},
		Handler: handleWebFetch,
	})
}

func handleWebSearch(ctx context.Context, _ string, raw json.RawMessage, _ Policy) (Result, error) {
	var in webSearchInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return Result{Output: "query is required", IsError: true}, nil
	}
	limit := in.MaxResults
	if limit <= 0 {
		limit = defaultWebMaxResults
	}
	if limit > maxWebResults {
		limit = maxWebResults
	}
	engine, hits, err := webSearch(ctx, query, limit)
	if err != nil {
		return Result{Output: "web search failed: " + err.Error(), IsError: true}, nil
	}
	return Result{Output: formatWebHits(engine, query, hits)}, nil
}

func handleWebFetch(ctx context.Context, _ string, raw json.RawMessage, pol Policy) (Result, error) {
	var in webFetchInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	rawURL := strings.TrimSpace(in.URL)
	if rawURL == "" {
		return Result{Output: "url is required", IsError: true}, nil
	}
	limit := in.MaxChars
	if limit <= 0 {
		limit = defaultWebFetchChars
	}
	if limit < 500 {
		limit = 500
	}
	if limit > maxWebFetchChars {
		limit = maxWebFetchChars
	}
	page, err := webFetch(ctx, rawURL, limit, pol)
	if err != nil {
		return Result{Output: "web fetch failed: " + err.Error(), IsError: true}, nil
	}
	return Result{Output: formatWebPage(page)}, nil
}

func webSearch(ctx context.Context, query string, limit int) (string, []webSearchHit, error) {
	if base := searxngBase(); base != "" {
		u, err := url.Parse(base)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", nil, fmt.Errorf("invalid SearXNG URL configuration")
		}
		endpoint := strings.TrimRight(base, "/") + "/search?q=" + url.QueryEscape(query) + "&format=json"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return "", nil, err
		}
		resp, err := webDo(ctx, req)
		if err != nil {
			return "", nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", nil, fmt.Errorf("searxng: HTTP %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxWebResponseBytes))
		if err != nil {
			return "", nil, err
		}
		var data struct {
			Results []struct {
				Title   string `json:"title"`
				URL     string `json:"url"`
				Content string `json:"content"`
			} `json:"results"`
		}
		if err := json.Unmarshal(body, &data); err != nil {
			return "", nil, fmt.Errorf("searxng: invalid JSON response")
		}
		hits := parseSearxngResults(data.Results, limit)
		return "searxng", hits, nil
	}
	ddgURL := "https://html.duckduckgo.com/html/"
	if _, err := validateWebURL(ctx, ddgURL, webAllowPrivate(ctx)); err != nil {
		return "", nil, err
	}
	form := url.Values{}
	form.Set("q", query)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ddgURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := webDo(ctx, req)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("duckduckgo: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWebResponseBytes))
	if err != nil {
		return "", nil, err
	}
	hits := parseDuckDuckGoHTML(string(body), limit)
	if len(hits) == 0 {
		return "", nil, errors.New("duckduckgo returned no results (possible captcha/rate limit; configure SearXNG with WE_WEB_SEARXNG_URL to use a local instance)")
	}
	return "duckduckgo", hits, nil
}

func parseSearxngResults(rows []struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}, limit int) []webSearchHit {
	hits := make([]webSearchHit, 0, limit)
	for _, r := range rows {
		if len(hits) >= limit {
			break
		}
		u := strings.TrimSpace(r.URL)
		if u == "" {
			continue
		}
		hits = append(hits, webSearchHit{
			Title:   strings.TrimSpace(r.Title),
			URL:     u,
			Snippet: collapseWebSpace(r.Content),
		})
	}
	return hits
}

var (
	webAnchorRe   = regexp.MustCompile(`(?is)<a\b[^>]*class="[^"]*result__a[^"]*"[^>]*>([\s\S]*?)</a>`)
	webSnippetRe  = regexp.MustCompile(`(?is)<a\b[^>]*class="[^"]*result__snippet[^"]*"[^>]*>([\s\S]*?)</a>`)
	webHrefRe     = regexp.MustCompile(`(?i)\bhref="([^"]+)"`)
	webCommentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
	webScriptRe   = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	webStyleRe    = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	webNoScriptRe = regexp.MustCompile(`(?is)<noscript\b[^>]*>.*?</noscript>`)
	webTemplateRe = regexp.MustCompile(`(?is)<template\b[^>]*>.*?</template>`)
	webSVGRe      = regexp.MustCompile(`(?is)<svg\b[^>]*>.*?</svg>`)
	webBrRe       = regexp.MustCompile(`(?i)<br\s*/?>`)
	webBlockRe    = regexp.MustCompile(`(?i)</(p|div|li|tr|h[1-6]|section|article|pre|blockquote)>`)
	webLIRe       = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	webTagRe      = regexp.MustCompile(`(?s)<[^>]+>`)
	webTitleRe    = regexp.MustCompile(`(?is)<title\b[^>]*>([\s\S]*?)</title>`)
)

func parseDuckDuckGoHTML(body string, limit int) []webSearchHit {
	snips := make([]string, 0)
	for _, m := range webSnippetRe.FindAllStringSubmatch(body, -1) {
		if len(m) > 1 {
			snips = append(snips, webHTMLToText(m[1]))
		}
	}
	var hits []webSearchHit
	for _, m := range webAnchorRe.FindAllStringSubmatch(body, -1) {
		if len(hits) >= limit {
			break
		}
		if len(m) < 2 {
			continue
		}
		href := ""
		if hm := webHrefRe.FindStringSubmatch(m[0]); len(hm) > 1 {
			href = html.UnescapeString(hm[1])
		}
		target := unwrapDuckDuckGoURL(href)
		title := webHTMLToText(m[1])
		if target == "" || title == "" {
			continue
		}
		snippet := ""
		if len(hits) < len(snips) {
			snippet = snips[len(hits)]
		}
		hits = append(hits, webSearchHit{Title: title, URL: target, Snippet: snippet})
	}
	return hits
}

func unwrapDuckDuckGoURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	if !strings.HasPrefix(raw, "http") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if target := u.Query().Get("uddg"); target != "" {
		decoded, err := url.QueryUnescape(target)
		if err == nil {
			return decoded
		}
		return target
	}
	return u.String()
}

func webHTMLToText(input string) string {
	s := webCommentRe.ReplaceAllString(input, " ")
	s = webScriptRe.ReplaceAllString(s, " ")
	s = webStyleRe.ReplaceAllString(s, " ")
	s = webNoScriptRe.ReplaceAllString(s, " ")
	s = webTemplateRe.ReplaceAllString(s, " ")
	s = webSVGRe.ReplaceAllString(s, " ")
	s = webBrRe.ReplaceAllString(s, "\n")
	s = webBlockRe.ReplaceAllString(s, "\n")
	s = webLIRe.ReplaceAllString(s, "- ")
	s = webTagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, line := range lines {
		line = strings.Join(strings.Fields(strings.ReplaceAll(line, "\u00a0", " ")), " ")
		if line == "" {
			if len(out) > 0 && !blank {
				out = append(out, "")
			}
			blank = true
			continue
		}
		out = append(out, line)
		blank = false
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func webHTMLTitle(input string) string {
	m := webTitleRe.FindStringSubmatch(input)
	if len(m) < 2 {
		return ""
	}
	return collapseWebSpace(html.UnescapeString(webTagRe.ReplaceAllString(m[1], " ")))
}

func collapseWebSpace(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " ")
}

func formatWebHits(engine, query string, hits []webSearchHit) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Search (%s) for: %s\n\n", engine, query)
	for i, h := range hits {
		fmt.Fprintf(&b, "%d. %s\n   %s\n", i+1, h.Title, h.URL)
		if h.Snippet != "" {
			fmt.Fprintf(&b, "   %s\n", h.Snippet)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatWebPage(p webFetchPage) string {
	head := make([]string, 0, 4)
	if p.Title != "" {
		head = append(head, "Title: "+p.Title)
	}
	head = append(head, "URL: "+p.URL)
	status := fmt.Sprintf("Status: %d", p.Status)
	if p.ContentType != "" {
		status += " (" + p.ContentType + ")"
	}
	head = append(head, status)
	if p.Truncated {
		head = append(head, "(truncated)")
	}
	return strings.Join(head, "\n") + "\n\n" + p.Text
}

func webFetch(ctx context.Context, rawURL string, maxChars int, _ Policy) (webFetchPage, error) {
	u, err := validateWebURL(ctx, rawURL, webAllowPrivate(ctx))
	if err != nil {
		return webFetchPage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return webFetchPage{}, err
	}
	resp, err := webDo(ctx, req)
	if err != nil {
		return webFetchPage{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if !webTextualContentType(mediaType) {
		return webFetchPage{}, fmt.Errorf("unsupported content-type: %s (web_fetch returns text only)", contentType)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWebResponseBytes+1))
	if err != nil {
		return webFetchPage{}, err
	}
	truncated := false
	if len(body) > maxWebResponseBytes {
		body = body[:maxWebResponseBytes]
		truncated = true
	}
	textBody := string(body)
	looksHTML := strings.Contains(mediaType, "html") || strings.Contains(mediaType, "xml") ||
		strings.Contains(strings.ToLower(textBody[:minInt(len(textBody), 2048)]), "<html") ||
		strings.Contains(strings.ToLower(textBody[:minInt(len(textBody), 2048)]), "<body")
	title := ""
	text := ""
	if looksHTML {
		title = webHTMLTitle(textBody)
		text = webHTMLToText(textBody)
	} else {
		text = strings.TrimSpace(textBody)
	}
	if len([]rune(text)) > maxChars {
		text = string([]rune(text)[:maxChars])
		truncated = true
	}
	finalURL := u.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return webFetchPage{
		URL:         finalURL,
		Status:      resp.StatusCode,
		ContentType: contentType,
		Title:       title,
		Text:        text,
		Truncated:   truncated,
	}, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func webTextualContentType(mediaType string) bool {
	if mediaType == "" {
		return true
	}
	if strings.HasPrefix(mediaType, "text/") {
		return true
	}
	switch mediaType {
	case "application/json", "application/xml", "application/xhtml+xml",
		"application/javascript", "application/ecmascript", "application/yaml",
		"application/x-yaml", "application/rss+xml", "application/atom+xml":
		return true
	}
	return strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml")
}

func validateWebURL(ctx context.Context, raw string, allowPrivate bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("invalid url: empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %v", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme: %s (only http/https)", u.Scheme)
	}
	if u.Hostname() == "" {
		return nil, errors.New("invalid url: missing host")
	}
	if u.User != nil {
		return nil, errors.New("invalid url: credentials in URL are not allowed")
	}
	host := u.Hostname()
	if offlineWebEnabled() && !isLoopbackHost(host) {
		return nil, fmt.Errorf("offline mode blocks network request to %s", u.Host)
	}
	if allowPrivate {
		return u, nil
	}
	if ip := net.ParseIP(host); ip != nil {
		if isPrivateWebIP(ip) {
			return nil, fmt.Errorf("refusing private address %s for %s", ip.String(), host)
		}
		return u, nil
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
	if err != nil {
		return nil, fmt.Errorf("dns lookup failed for %s: %v", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("dns lookup failed for %s: no addresses", host)
	}
	for _, addr := range addrs {
		if isPrivateWebIP(addr.IP) {
			return nil, fmt.Errorf("refusing private address %s for %s", addr.IP.String(), host)
		}
	}
	return u, nil
}

func isPrivateWebIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		a, b := int(v4[0]), int(v4[1])
		if a == 0 || a == 10 || a == 127 || a >= 224 {
			return true
		}
		if a == 169 && b == 254 {
			return true
		}
		if a == 172 && b >= 16 && b <= 31 {
			return true
		}
		if a == 192 && b == 168 {
			return true
		}
		if a == 100 && b >= 64 && b <= 127 {
			return true
		}
		if a == 192 && b == 0 && (v4[2] == 0 || v4[2] == 2) {
			return true
		}
		if a == 198 && (b == 18 || b == 19) {
			return true
		}
	}
	if v6 := ip.To16(); v6 != nil && ip.To4() == nil {
		if v6[0] == 0xfc || v6[0] == 0xfd {
			return true
		}
	}
	return false
}

func webAllowPrivate(ctx context.Context) bool {
	if ctx != nil {
		if v, ok := ctx.Value(webAllowPrivateKey{}).(bool); ok {
			return v
		}
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_WEB_ALLOW_PRIVATE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func offlineWebEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WE_OFFLINE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isLoopbackHost(host string) bool {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func searxngBase() string {
	for _, key := range []string{"WE_WEB_SEARXNG_URL", "SEARXNG_URL"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func webTimeout() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("WE_WEB_TIMEOUT_MS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return time.Duration(n) * time.Millisecond
		}
	}
	return defaultWebTimeout
}

func webDo(ctx context.Context, req *http.Request) (*http.Response, error) {
	timeout := webTimeout()
	req.Header.Set("User-Agent", webUserAgent)
	req.Header.Set("Accept", "*/*")
	if req.Header.Get("Accept-Language") == "" {
		req.Header.Set("Accept-Language", "en;q=0.8,ru;q=0.7")
	}
	base := http.DefaultTransport
	if ctx != nil {
		if rt, ok := ctx.Value(webTransportKey{}).(http.RoundTripper); ok && rt != nil {
			base = rt
		}
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: offlineWebTransport{base: base},
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= maxWebRedirects {
				return errors.New("too many redirects")
			}
			if _, err := validateWebURL(next.Context(), next.URL.String(), webAllowPrivate(next.Context())); err != nil {
				return err
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(err.Error()), "timeout") {
			return nil, fmt.Errorf("request timeout after %s: %w", timeout, err)
		}
		return nil, err
	}
	return resp, nil
}

type offlineWebTransport struct {
	base http.RoundTripper
}

func (t offlineWebTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if offlineWebEnabled() && !isLoopbackHost(req.URL.Hostname()) {
		return nil, fmt.Errorf("offline mode blocks network request to %s", req.URL.Host)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

// EOF: "web.go"
