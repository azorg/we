// File: "main.go"

// Command handbook generates the embedded bilingual we handbook reference
// topics and content tree from source registries, and checks their freshness,
// terminology, parity, links and size budget.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/azorg/we/internal/cmd"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tui"
	"github.com/azorg/we/pkg/menu"
)

const (
	// maxAuthoredTopicLines bounds one authored topic file (compactness).
	maxAuthoredTopicLines = 170
	// maxHandbookLines bounds the total topic lines per language.
	maxHandbookLines = 4000
)

// genTopic is one generated topic file.
type genTopic struct {
	// name is the file name under doc/handbook/<lang>/.
	name string

	// content is the full markdown file including front matter.
	content string
}

// langText returns the text for ru/en.
func langText(lang, ru, en string) string {
	if lang == "ru" {
		return ru
	}
	return en
}

// glossaryData holds parsed glossary terms, aliases and jargon regexes.
type glossaryData struct {
	// rows are the term table rows {term, definition, synonyms, jargon}.
	rows [][4]string

	// aliases maps lang -> alias -> canonical term.
	aliases map[string]map[string]string

	// jargon maps lang -> compiled forbidden jargon regexes.
	jargon map[string][]*regexp.Regexp
}

// readFile reads a file relative to root.
func readFile(root, rel string) (string, error) {
	// #nosec G304 -- reads repository source/doc files under the explicit root
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// parseTableCells splits a markdown table row into trimmed cells.
func parseTableCells(line string) []string {
	parts := strings.Split(line, "|")
	if len(parts) < 3 {
		return nil
	}
	out := make([]string, 0, len(parts)-2)
	for _, p := range parts[1 : len(parts)-1] {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

// parseGlossary parses doc/GLOSSARY.md terms, aliases and forbidden jargon.
func parseGlossary(root string) (*glossaryData, error) {
	text, err := readFile(root, "doc/GLOSSARY.md")
	if err != nil {
		return nil, err
	}
	gd := &glossaryData{aliases: map[string]map[string]string{"ru": {}, "en": {}}, jargon: map[string][]*regexp.Regexp{}}
	section := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			section = line
			continue
		}
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "|---") {
			continue
		}
		cells := parseTableCells(line)
		if strings.HasPrefix(section, "## 2.") && len(cells) == 4 && !strings.HasPrefix(cells[0], "Термин") {
			gd.rows = append(gd.rows, [4]string{cells[0], cells[1], cells[2], cells[3]})
			ruTerm, enTerm := splitTerm(cells[0])
			addAliases(gd.aliases["ru"], cells[2], ruTerm)
			addAliases(gd.aliases["ru"], cells[3], ruTerm)
			addAliases(gd.aliases["en"], cells[2], enTerm)
			addAliases(gd.aliases["en"], cells[3], enTerm)
			for _, form := range splitForms(cells[3]) {
				addJargon(gd, form)
			}
			continue
		}
		if strings.HasPrefix(section, "## 3.") && len(cells) >= 2 && !strings.HasPrefix(cells[0], "Жаргонизм") {
			for _, form := range splitForms(cells[0]) {
				addJargon(gd, form)
			}
		}
	}
	return gd, nil
}

// splitForms splits a comma-separated jargon cell into forms.
func splitForms(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "—" || raw == "-" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		form := strings.Trim(strings.TrimSpace(part), "` ")
		form = strings.TrimSpace(strings.TrimSuffix(form, "(EN)"))
		form = strings.TrimSpace(strings.TrimSuffix(form, "(en)"))
		if form == "" || form == "—" || form == "-" {
			continue
		}
		out = append(out, form)
	}
	return out
}

// hasCyrillic reports whether s contains Cyrillic letters.
func hasCyrillic(s string) bool {
	for _, r := range s {
		if r >= 'а' && r <= 'я' || r == 'ё' {
			return true
		}
	}
	return false
}

// addJargon registers a forbidden form with a Go-compatible word boundary.
func addJargon(gd *glossaryData, form string) {
	form = strings.ToLower(strings.TrimSpace(form))
	if form == "" {
		return
	}
	lang := "en"
	if hasCyrillic(form) {
		lang = "ru"
	}
	re, err := regexp.Compile(`(?i)(^|[^a-zа-яё0-9_-])` + regexp.QuoteMeta(form) + `([^a-zа-яё0-9_-]|$)`)
	if err != nil {
		return
	}
	gd.jargon[lang] = append(gd.jargon[lang], re)
}

// splitTerm splits "термин (english term)" into its RU and EN parts.
func splitTerm(cell string) (string, string) {
	cell = strings.Trim(strings.TrimSpace(cell), "`")
	if open := strings.LastIndex(cell, " ("); open > 0 && strings.HasSuffix(cell, ")") {
		ru := strings.TrimSpace(cell[:open])
		en := strings.TrimSpace(cell[open+2 : len(cell)-1])
		if ru != "" && en != "" {
			return ru, en
		}
	}
	return cell, cell
}

// addAliases adds comma-separated alias forms pointing at canonical.
func addAliases(dst map[string]string, raw, canonical string) {
	if canonical == "" {
		return
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "—" || raw == "-" {
		return
	}
	canonical = strings.Trim(canonical, "` ")
	for _, part := range strings.Split(raw, ",") {
		alias := strings.ToLower(strings.Trim(strings.TrimSpace(part), "` "))
		if alias == "" || alias == "—" || alias == "-" {
			continue
		}
		if _, ok := dst[alias]; !ok {
			dst[alias] = canonical
		}
	}
}

// renderTerms renders the generated terms topic from the glossary table.
func renderTerms(gd *glossaryData, lang string) genTopic {
	title := langText(lang, "Термины и разговорные формы", "Terms and colloquial forms")
	summary := langText(lang, "Глоссарий терминов, синонимов и понимаемых разговорных форм", "Glossary of terms, synonyms and understood colloquial forms")
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: terms\ntitle: %s\nsummary: %s\ntags: [термины, глоссарий, terms, glossary, жаргонизм]\n---\n\n", title, summary)
	fmt.Fprintf(&b, "# %s\n\n", title)
	if lang == "ru" {
		b.WriteString("Единый словарь терминов `we` (из нормативного глоссария проекта). Колонка «понимаемые разговорные формы» показывает, как поиск и ответы понимают жаргонизмы пользователя; в текстах справочника используются нормативные термины.\n\n")
	} else {
		b.WriteString("Unified `we` term glossary (derived from the project glossary). The \"understood colloquial forms\" column shows how search and answers interpret user jargon; handbook prose uses normative terms.\n\n")
	}
	if lang == "ru" {
		b.WriteString("| Термин (RU / EN) | Определение | Допустимые синонимы | Понимаемые разговорные формы |\n|---|---|---|---|\n")
	} else {
		b.WriteString("| Term (RU / EN) | Definition (glossary) | Allowed synonyms | Understood colloquial forms |\n|---|---|---|---|\n")
	}
	for _, row := range gd.rows {
		def := strings.ReplaceAll(row[1], "\n", " ")
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", row[0], def, row[2], row[3])
	}
	return genTopic{name: "90-terms.md", content: b.String()}
}

// renderCLI renders the generated CLI reference topic.
func renderCLI(lang string) genTopic {
	title := langText(lang, "Референс CLI", "CLI reference")
	summary := langText(lang, "Все команды, подкоманды, опции и переменные окружения we", "All we commands, subcommands, options and environment variables")
	specs := cmd.HandbookCLIHelp()
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: reference-cli\ntitle: %s\nsummary: %s\ntags: [cli, команды, флаги, env, reference]\n---\n\n", title, summary)
	fmt.Fprintf(&b, "# %s\n\n", title)
	for _, sp := range specs {
		fmt.Fprintf(&b, "## `we %s`\n\n", sp.Name)
		if sp.Usage != "" {
			fmt.Fprintf(&b, "- usage: `%s`\n", sp.Usage)
		}
		if sp.Summary != "" {
			fmt.Fprintf(&b, "- %s\n", sp.Summary)
		}
		if sp.Description != "" {
			fmt.Fprintf(&b, "- %s\n", oneLine(sp.Description))
		}
		if len(sp.Commands) > 0 {
			b.WriteString("- " + langText(lang, "подкоманды", "subcommands") + ":\n")
			for _, c := range sp.Commands {
				fmt.Fprintf(&b, "  - `%s` — %s\n", c[0], oneLine(c[1]))
			}
		}
		if len(sp.Env) > 0 {
			b.WriteString("- env:\n")
			for _, e := range sp.Env {
				fmt.Fprintf(&b, "  - `%s` — %s\n", e[0], oneLine(e[1]))
			}
		}
		if len(sp.Flags) > 0 {
			b.WriteString("- " + langText(lang, "опции", "options") + ":\n")
			for _, f := range sp.Flags {
				name := "--" + f.Name
				if f.Type != "" {
					name += " <" + f.Type + ">"
				}
				if f.Default != "" {
					name += " = " + f.Default
				}
				fmt.Fprintf(&b, "  - `%s` — %s\n", name, oneLine(f.Desc))
			}
		}
		if len(sp.Examples) > 0 {
			b.WriteString("- " + langText(lang, "примеры", "examples") + ":\n")
			for _, ex := range sp.Examples {
				fmt.Fprintf(&b, "  - `%s`\n", ex)
			}
		}
		b.WriteString("\n")
	}
	return genTopic{name: "91-reference-cli.md", content: b.String()}
}

// renderTUI renders the TUI reference topic (slash commands, keybindings,
// footer parameters).
func renderTUI(lang string) genTopic {
	title := langText(lang, "Референс TUI", "TUI reference")
	summary := langText(lang, "Slash-команды, клавиши и параметры футера", "Slash commands, keys and footer fields")
	cmds := tui.HandbookCommandRefs()
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: reference-tui\ntitle: %s\nsummary: %s\ntags: [tui, команды, клавиши, футер, reference]\n---\n\n", title, summary)
	fmt.Fprintf(&b, "# %s\n\n", title)
	b.WriteString("## " + langText(lang, "Slash-команды", "Slash commands") + "\n\n")
	for _, c := range cmds {
		fmt.Fprintf(&b, "- `%s` — %s", c.Name, oneLine(c.Short))
		if c.Usage != "" && c.Usage != c.Name {
			fmt.Fprintf(&b, " (`%s`)", c.Usage)
		}
		b.WriteString("\n")
		if len(c.Args) > 0 {
			for _, a := range c.Args {
				fmt.Fprintf(&b, "  - arg `%s` — %s\n", a[0], oneLine(a[1]))
			}
		}
		if c.Description != "" && c.Description != c.Short {
			fmt.Fprintf(&b, "  - %s\n", oneLine(c.Description))
		}
	}
	b.WriteString("\n## " + langText(lang, "Клавиши и действия", "Keys and actions") + "\n\n")
	actions := config.KeyActions()
	sort.Strings(actions)
	defs := config.DefaultKeybindings()
	for _, a := range actions {
		bindings := strings.Join(defs[a], ", ")
		desc := oneLine(config.KeyActionDesc(a))
		fmt.Fprintf(&b, "- `%s` (%s) — %s\n", a, bindings, desc)
	}
	b.WriteString("\n## " + langText(lang, "Поля футера", "Footer fields") + "\n\n")
	footers := []struct{ f, ru, en string }{
		{"<path> [(<branch>)]", "рабочий каталог (ветка только в git-репозитории; `~` для домашнего каталога)", "working directory (branch only inside a git repository; `~` for home)"},
		{"<model|not configured>", "модель сессии или `not configured` до настройки", "session model or `not configured` before setup"},
		{"<used>%/<total>", "контекст последнего вызова; ~ перед процентом — оценка промпта, инструментов и истории, не расход", "latest call context; ~ before the percentage estimates the prompt, tools and history, not session usage"},
		{"<cost>", "суммарная стоимость сессии (строка 2 в обоих режимах; в работе обновляется в реальном времени)", "cumulative session cost (line 2 in both modes; live-updated while working)"},
		{"<policy>/<source>", "политика маскирования и источник (`user|project|session`); `ask` не показывается", "redaction policy and source (`user|project|session`); `ask` is hidden"},
		{"sess:<id>", "идентификатор сессии", "session identifier"},
		{"↑<in> ↓<out>", "суммарные токены сессии (вход/выход, включая субагентов)", "session total tokens (input/output, including subagents)"},
		{"tx:<bytes> rx:<bytes>", "объём переданных/принятых байт", "transferred/received bytes"},
		{"<mode>", "режим прав (chat/ask/accept/full-access)", "permission mode (chat/ask/accept/full-access)"},
		{"think:<level>", "уровень thinking (off..max)", "thinking level (off..max)"},
		{"perm:<N>", "число активных правил прав", "number of active permission rules"},
		{"sub:<running>/<total>", "субагенты текущего хода", "subagents of the current turn"},
		{"Working / Retrying / tok/s", "индикатор работы, повтора и скорости вывода", "working/retry indicator and output speed"},
		{"↓ Jump to latest message · Ctrl+End", "подсказка перехода к последнему сообщению", "jump-to-latest hint"},
	}
	for _, f := range footers {
		fmt.Fprintf(&b, "- `%s` — %s\n", f.f, langText(lang, f.ru, f.en))
	}
	b.WriteString("\n")
	return genTopic{name: "92-reference-tui.md", content: b.String()}
}

// renderConfig renders the generated configuration reference topic.
func renderConfig(lang string) genTopic {
	title := langText(lang, "Референс конфигурации", "Configuration reference")
	summary := langText(lang, "Все пути настроек we и их назначение", "All we configuration paths and their purpose")
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: reference-config\ntitle: %s\nsummary: %s\ntags: [конфигурация, ключи, config, models, mcp, permissions, reference]\n---\n\n", title, summary)
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "%s\n\n", langText(lang,
		"Путь задаётся как `<команда> <путь>` (например, `we config ui.lang ru`, в TUI `/config ui.lang ru`); сброс — `unset <путь>`.",
		"A path is addressed as `<command> <path>` (for example `we config ui.lang ru`, in TUI `/config ui.lang ru`); reset with `unset <path>`."))
	tree := config.BuildMenuTree()
	for _, branch := range tree.Root().Children {
		fmt.Fprintf(&b, "## `%s`\n\n", branch.ID)
		var walk func(n *menu.Node)
		walk = func(n *menu.Node) {
			for _, ch := range n.Children {
				if ch.Kind == menu.KindOption || ch.Kind == menu.KindCollection {
					leaf := strings.TrimPrefix(ch.Path, branch.ID+":")
					desc := oneLine(ch.Description)
					if desc == "" {
						desc = oneLine(ch.Title)
					}
					if len(desc) > 150 {
						desc = desc[:150] + "…"
					}
					fmt.Fprintf(&b, "- `%s %s` — %s\n", branch.ID, leaf, desc)
				}
				walk(ch)
			}
		}
		walk(branch)
		b.WriteString("\n")
	}
	return genTopic{name: "93-reference-config.md", content: b.String()}
}

// extractMatch returns unique sorted matches of re in text.
func extractMatch(re *regexp.Regexp, text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		v := strings.TrimSpace(m[1])
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// fileTexts returns concatenated contents of files matching pattern.
func fileTexts(root, pattern string, skip func(string) bool) (string, error) {
	files, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, f := range files {
		if skip != nil && skip(filepath.Base(f)) {
			continue
		}
		// #nosec G304 -- reads repository source/doc files under the explicit root
		data, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		b.Write(data)
		b.WriteString("\n")
	}
	return b.String(), nil
}

// extractTools returns built-in tool names from the tools package sources.
func extractTools(root string) ([]string, error) {
	text, err := fileTexts(root, "internal/tools/*.go", func(name string) bool { return strings.HasSuffix(name, "_test.go") })
	if err != nil {
		return nil, err
	}
	names := extractMatch(regexp.MustCompile(`Name:\s*"([a-z0-9_]+)"`), text)
	names = append(names, extractMatch(regexp.MustCompile(`Web(?:Search|Fetch)ToolName\s*=\s*"([a-z0-9_]+)"`), text)...)
	names = append(names, extractMatch(regexp.MustCompile(`"handbook"`), text)...)
	return uniqueSorted(names), nil
}

// uniqueSorted deduplicates and sorts values.
func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// extractEvents returns event/hook names emitted by the core and extensions.
func extractEvents(root string) ([]string, error) {
	coreText, err := fileTexts(root, "internal/core/*.go", func(name string) bool { return strings.HasSuffix(name, "_test.go") })
	if err != nil {
		return nil, err
	}
	events := extractMatch(regexp.MustCompile(`Event\w+\s+EventType\s*=\s*"([a-z0-9_]+)"`), coreText)
	events = append(events, extractMatch(regexp.MustCompile(`emitExtension\("([a-z0-9_]+)"`), coreText)...)
	events = append(events, extractMatch(regexp.MustCompile(`collect\([^\n]*"([a-z0-9_]+_compact)"`), coreText)...)
	extConst, err := readFile(root, "pkg/ext/const.go")
	if err == nil {
		events = append(events, extractMatch(regexp.MustCompile(`ToolFilterHook\s*=\s*"([a-z0-9_]+)"`), extConst)...)
	}
	return uniqueSorted(events), nil
}

// extractManifestFields returns Manifest yaml field names and comments.
func extractManifestFields(root string) ([][2]string, error) {
	text, err := readFile(root, "pkg/ext/interface.go")
	if err != nil {
		return nil, err
	}
	var out [][2]string
	inStruct := false
	comment := ""
	reField := regexp.MustCompile(`^\s*([A-Z]\w+)\s+.*yaml:"([^",]+)`)
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "type Manifest struct") {
			inStruct = true
			continue
		}
		if !inStruct {
			continue
		}
		if trimmed == "}" {
			break
		}
		if strings.HasPrefix(trimmed, "//") {
			comment = strings.TrimSpace(strings.TrimPrefix(trimmed, "//"))
			continue
		}
		if m := reField.FindStringSubmatch(line); m != nil {
			out = append(out, [2]string{m[2], comment})
			comment = ""
		}
	}
	return out, nil
}

// luaTableModule maps a Go table variable to its we module name.
func luaTableModule(v string) string {
	switch v {
	case "weTable":
		return ""
	case "jsonTable":
		return "json"
	}
	if strings.HasSuffix(v, "Table") {
		return strings.ToLower(strings.TrimSuffix(v, "Table"))
	}
	return ""
}

// extractLuaAPI returns global functions and we module functions from source.
func extractLuaAPI(root string) ([]string, error) {
	text, err := fileTexts(root, "pkg/ext/lua*.go", func(name string) bool { return strings.HasSuffix(name, "_test.go") })
	if err != nil {
		return nil, err
	}
	var syms []string
	syms = append(syms, extractMatch(regexp.MustCompile(`L\.SetGlobal\("([A-Za-z0-9_]+)"`), text)...)
	reBlock := regexp.MustCompile(`(?s)setLuaFields\((\w+),\s*map\[string\]lua\.LValue\{(.*?)\n\t\}\)`)
	reKey := regexp.MustCompile(`"([A-Za-z0-9_]+)":`)
	for _, m := range reBlock.FindAllStringSubmatch(text, -1) {
		mod := luaTableModule(m[1])
		for _, k := range extractMatch(reKey, m[2]) {
			if mod == "" {
				if m[1] == "weTable" {
					syms = append(syms, "we."+k)
				} else {
					syms = append(syms, "we."+k)
				}
			} else {
				syms = append(syms, "we."+mod+"."+k)
			}
		}
	}
	reRaw := regexp.MustCompile(`(\w+)\.RawSetString\("([A-Za-z0-9_]+)",\s*L\.NewFunction`)
	for _, m := range reRaw.FindAllStringSubmatch(text, -1) {
		mod := luaTableModule(m[1])
		switch m[1] {
		case "sessionState":
			syms = append(syms, "we.session.state."+m[2])
		case "weTable", "jsonTable", "sessionTable", "storageTable", "netTable", "httpTable", "wsTable",
			"providersTable", "authTable", "oauthTable", "modelTable", "agentTable", "configTable", "eventsTable":
			if mod == "" {
				syms = append(syms, "we."+m[2])
			} else {
				syms = append(syms, "we."+mod+"."+m[2])
			}
		}
	}
	return uniqueSorted(syms), nil
}

// apiCurated holds curated one-line API signatures with RU/EN descriptions.
var apiCurated = []struct{ sig, ru, en string }{
	{"registerTool{name, description, schema, handler}", "зарегистрировать инструмент расширения (tools)", "register an extension tool"},
	{"registerCommand{name, description, handler}", "зарегистрировать команду /<name>", "register a /<name> command"},
	{"registerShortcut{key, name, handler}", "зарегистрировать горячую клавишу", "register a shortcut key"},
	{"registerFlag{name, description, handler}", "зарегистрировать длинную опцию", "register a long flag"},
	{"registerProvider{name, ...}", "зарегистрировать провайдера (permissions.providers)", "register a dynamic provider (permissions.providers)"},
	{"registerRenderer{kind, ...} / registerMessageRenderer / registerEntryRenderer / registerToolRenderer", "пользовательский рендерер UI", "custom UI renderer"},
	{"on(event, handler)", "подписаться на событие/хук (message_end, turn_end, tool_call, tool_call_before, agent_settled, subagent_start, subagent_end, session_before_compact, ...)", "subscribe to an event/hook"},
	{"we.permission(name)", "проверить право из манифеста", "check a manifest permission"},
	{"we.config.get(key) / set(key, value) / schema()", "чтение/запись настроек we по схеме", "read/write we configuration by schema"},
	{"we.net.request(url|opts) / net.request(opts)", "HTTP(S)-запрос (permissions.net / net-ask)", "HTTP(S) request (permissions.net / net-ask)"},
	{"we.http.serve(opts) -> url(), port(), stop()", "HTTP(S)/WebSocket-сервер (permissions.listen)", "HTTP(S)/WebSocket server (permissions.listen)"},
	{"we.ws.connect(url, opts) -> send, receive, close, subprotocol", "WebSocket-клиент", "WebSocket client"},
	{"we.db.open(name) / we.db.list(); handle: exec, query, transaction, user_version, set_user_version, close", "SQLite в изолированном каталоге (permissions.db)", "SQLite in an isolated directory (permissions.db)"},
	{"we.model.complete(messages, opts) / list() / current() / select(ref)", "вызов модели (permissions.model)", "model call (permissions.model)"},
	{"we.providers.register(spec) / remove(name)", "динамические провайдеры в памяти", "in-memory dynamic providers"},
	{"we.auth.set(provider, type, secret) / status(provider) / delete(provider)", "учётные данные провайдеров (permissions.auth)", "provider credentials (permissions.auth)"},
	{"we.oauth.device_start / token / refresh; authorize_start / poll / cancel", "OAuth device-flow и браузерный PKCE", "OAuth device flow and browser PKCE"},
	{"we.agent.spawn(role, prompt, opts)", "запустить субагента по роли (permissions.agent)", "spawn a subagent by role (permissions.agent)"},
	{"we.session.messages() / we.session.state.get|set|delete|list(key)", "сообщения сессии и состояние ветви сессии", "session messages and branch session state"},
	{"we.storage.get|set|delete|list|namespace", "хранилище расширения ~/.we/ext-state/<name>.json (0600)", "extension storage ~/.we/ext-state/<name>.json (0600)"},
	{"we.settings.get(key)", "значение параметра расширения из манифеста config", "extension setting value from manifest config"},
	{"we.fs.read(path) / write(path, content) / list(path)", "файловые операции в workspace (permissions.fs)", "file operations in workspace (permissions.fs)"},
	{"we.exec.capture(command, argv, opts) / we.exec.run(command, args)", "запуск команды без оболочки (permissions.exec)", "shell-free command execution (permissions.exec)"},
	{"we.secrets.get(name)", "значение окружения по allowlist (permissions.secrets)", "environment value by allowlist (permissions.secrets)"},
	{"we.time.unix_ms() / monotonic_ms() / sleep_ms(n)", "время и пауза", "time and sleep"},
	{"we.log(...) / we.logger.{flood,trace,debug,info,warn,error}(message, fields)", "журналирование расширения (permissions.log)", "extension logging (permissions.log)"},
	{"we.events.emit(name, payload)", "отправить внутреннее событие", "emit an internal event"},
	{"we.ui.notify / setStatus / setWidget / clearWidget / setHeader / setFooter / setWorkingMessage / setWorkingIndicator / setHiddenThinkingLabel / select / confirm / input / editor", "UI-мост TUI: уведомления, виджеты, диалоги", "TUI UI bridge: notifications, widgets, dialogs"},
	{"we.ui.custom / removeCustom", "пользовательский оверлей UI", "custom UI overlay"},
	{"json.encode(value) / json.decode(text)", "JSON-помощники", "JSON helpers"},
	{"ctx.session_id / ctx.workdir / ctx.timeout_ms / ctx.request_id / ctx.route", "контекст вызова (только чтение)", "call context (read-only)"},
}

// renderTools renders tools, events, manifest fields, permission modes and
// provider API types.
func renderTools(root, lang string) (genTopic, error) {
	tools, err := extractTools(root)
	if err != nil {
		return genTopic{}, err
	}
	events, err := extractEvents(root)
	if err != nil {
		return genTopic{}, err
	}
	fields, err := extractManifestFields(root)
	if err != nil {
		return genTopic{}, err
	}
	title := langText(lang, "Референс инструментов, событий и манифеста", "Tools, events and manifest reference")
	summary := langText(lang, "Инструменты, события/хуки, поля манифеста, режимы прав и типы API", "Tools, events/hooks, manifest fields, permission modes and API types")
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: reference-tools\ntitle: %s\nsummary: %s\ntags: [инструменты, события, хуки, манифест, права, reference]\n---\n\n", title, summary)
	fmt.Fprintf(&b, "# %s\n\n", title)
	b.WriteString("## " + langText(lang, "Встроенные инструменты", "Built-in tools") + "\n\n")
	for _, name := range tools {
		fmt.Fprintf(&b, "- `%s`\n", name)
	}
	b.WriteString("\n## " + langText(lang, "События и хуки", "Events and hooks") + "\n\n")
	for _, ev := range events {
		fmt.Fprintf(&b, "- `%s`\n", ev)
	}
	b.WriteString("\n## " + langText(lang, "Поля манифеста расширения", "Extension manifest fields") + "\n\n")
	for _, f := range fields {
		fmt.Fprintf(&b, "- `%s` — %s\n", f[0], oneLine(f[1]))
	}
	b.WriteString("\n## " + langText(lang, "Режимы прав", "Permission modes") + "\n\n")
	modes := []struct{ m, ru, en string }{
		{"chat", "по умолчанию: действия требуют разрешения", "default: actions require approval"},
		{"ask / read-all", "чтение разрешено, изменения требуют подтверждения", "read allowed, changes require approval"},
		{"accept-edits", "правки файлов в workspace разрешены", "workspace edits allowed"},
		{"full-access / all", "полный доступ без подтверждений", "full access without approvals"},
	}
	for _, m := range modes {
		fmt.Fprintf(&b, "- `%s` — %s\n", m.m, langText(lang, m.ru, m.en))
	}
	b.WriteString("\n## " + langText(lang, "Типы API провайдеров", "Provider API types") + "\n\n")
	for _, api := range []string{"anthropic-messages", "openai-completions", "google-generative-ai", "ollama"} {
		fmt.Fprintf(&b, "- `%s`\n", api)
	}
	b.WriteString("\n")
	return genTopic{name: "94-reference-tools.md", content: b.String()}, nil
}

// renderAPI renders the generated API reference topic.
func renderAPI(root, lang string) (genTopic, error) {
	extracted, err := extractLuaAPI(root)
	if err != nil {
		return genTopic{}, err
	}
	title := langText(lang, "Референс API расширений", "Extension API reference")
	summary := langText(lang, "Однострочные сигнатуры API Lua, Go/Python-моста, событий и MCP", "One-line signatures of Lua API, Go/Python bridge, events and MCP")
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: reference-api\ntitle: %s\nsummary: %s\ntags: [api, lua, go, python, mcp, расширения, reference]\n---\n\n", title, summary)
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "%s\n\n", langText(lang,
		"Однострочные сигнатуры с кратким описанием; полные параметры и примеры — в теме `extensions-guide` и полном руководстве `extensions`.",
		"One-line signatures with short descriptions; full parameters and examples are in topic `extensions-guide` and the full `extensions` manual."))
	b.WriteString("## " + langText(lang, "Lua API (основное)", "Lua API (main)") + "\n\n")
	listed := map[string]bool{}
	for _, c := range apiCurated {
		listed[c.sig] = true
		fmt.Fprintf(&b, "- `%s` — %s\n", c.sig, langText(lang, c.ru, c.en))
	}
	var extra []string
	for _, s := range extracted {
		if listed[s] {
			continue
		}
		// Skip module names (we.<module>) when functions exist for them.
		extra = append(extra, s)
		listed[s] = true
	}
	if len(extra) > 0 {
		b.WriteString("\n## " + langText(lang, "Извлечённые символы Lua", "Extracted Lua symbols") + "\n\n")
		for _, s := range extra {
			desc := langText(lang, "функция/поле Lua API (подробнее — `extensions`)", "Lua API function/field (details in `extensions`)")
			fmt.Fprintf(&b, "- `%s` — %s\n", s, desc)
		}
	}
	b.WriteString("\n## " + langText(lang, "Мост Go/Python (JSON-RPC)", "Go/Python bridge (JSON-RPC)") + "\n\n")
	for _, line := range []string{
		"config.get / config.set / config.schema",
		"net.request",
		"model.complete",
		"agent.spawn",
		"session.messages",
		"storage.get / storage.set",
		"events.emit",
		"permission",
		"ui.notify / ui.status / ui.widget / ui.header / ui.footer / ui.workingMessage / ui.workingIndicator / ui.hiddenThinkingLabel / ui.select / ui.confirm / ui.input / ui.editor",
	} {
		fmt.Fprintf(&b, "- `%s`\n", line)
	}
	b.WriteString("\n## " + langText(lang, "MCP — контракт сервера", "MCP — server contract") + "\n\n")
	for _, line := range []string{
		"initialize",
		"tools/list",
		"tools/call",
		"stdio: JSON-RPC 2.0 line-delimited on stdin/stdout",
		"http: POST /rpc (JSON-RPC 2.0), OAuth login/logout",
	} {
		fmt.Fprintf(&b, "- `%s`\n", line)
	}
	b.WriteString("\n")
	return genTopic{name: "95-reference-api.md", content: b.String()}, nil
}

// oneLine collapses whitespace and trims a single line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// layer2Spec maps a layer-2 document id to its source file for lang.
type layer2Spec struct {
	// id is the document identifier.
	id string

	// source returns the repository relative source path for lang.
	source func(lang string) string
}

// layer2Sources lists the layer-2 user documents embedded as-is.
var layer2Sources = []layer2Spec{
	{"manual", func(lang string) string { return "doc/manual/manual." + lang + ".md" }},
	{"extensions", func(lang string) string { return "doc/manual/extensions." + lang + ".md" }},
	{"extension-user-guide", func(lang string) string { return "doc/manual/extension-user-guide." + lang + ".md" }},
	{"faq", func(string) string { return "FAQ.md" }},
	{"features", func(string) string { return "FEATURES.md" }},
	{"readme", func(lang string) string {
		if lang == "en" {
			return "README.en.md"
		}
		return "README.md"
	}},
	{"roadmap", func(string) string { return "ROADMAP.md" }},
}

// generatedTopicNames are the generated files excluded from authored budgets.
var generatedTopicNames = map[string]bool{
	"90-terms.md": true, "91-reference-cli.md": true, "92-reference-tui.md": true,
	"93-reference-config.md": true, "94-reference-tools.md": true, "95-reference-api.md": true,
}

// desiredFiles builds the generated topic files and the embedded content tree.
func desiredFiles(root string, gd *glossaryData) (map[string]string, []string, error) {
	out := map[string]string{}
	var problems []string
	// Generated topics in doc/handbook/<lang>/.
	for _, lang := range []string{"ru", "en"} {
		toolsTopic, err := renderTools(root, lang)
		if err != nil {
			return nil, nil, err
		}
		apiTopic, err := renderAPI(root, lang)
		if err != nil {
			return nil, nil, err
		}
		gens := []genTopic{
			renderTerms(gd, lang),
			renderCLI(lang),
			renderTUI(lang),
			renderConfig(lang),
			toolsTopic,
			apiTopic,
		}
		for _, g := range gens {
			rel := filepath.ToSlash(filepath.Join("doc/handbook", lang, g.name))
			out[rel] = g.content
		}
	}
	// Authored topics doc/handbook/<lang>/*.md.
	topicsByLang := map[string][]string{}
	for _, lang := range []string{"ru", "en"} {
		matches, _ := filepath.Glob(filepath.Join(root, "doc", "handbook", lang, "*.md"))
		for _, path := range matches {
			name := filepath.Base(path)
			if generatedTopicNames[name] {
				continue
			}
			// #nosec G304 -- reads repository source/doc files under the explicit root
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, nil, err
			}
			rel := filepath.ToSlash(filepath.Join("doc/handbook", lang, name))
			if _, exists := out[rel]; !exists {
				out[rel] = string(data)
			}
			topicsByLang[lang] = append(topicsByLang[lang], name)
		}
		sort.Strings(topicsByLang[lang])
	}
	// Verify parity of authored topic file names.
	if strings.Join(topicsByLang["ru"], ",") != strings.Join(topicsByLang["en"], ",") {
		problems = append(problems, fmt.Sprintf("RU/EN authored topic files differ: ru=%v en=%v", topicsByLang["ru"], topicsByLang["en"]))
	}
	// Content tree: topics, docs, man, aliases.
	for rel, content := range out {
		parts := strings.Split(rel, "/")
		// doc/handbook/<lang>/<name>
		if len(parts) == 4 && parts[0] == "doc" && parts[1] == "handbook" {
			lang, name := parts[2], parts[3]
			out["internal/handbook/content/"+lang+"/topics/"+strings.TrimSuffix(name, ".md")+".txt"] = publicCopy(content, lang)
		}
	}
	for _, lang := range []string{"ru", "en"} {
		for _, spec := range layer2Sources {
			src := spec.source(lang)
			data, err := readFile(root, src)
			if err != nil {
				return nil, nil, err
			}
			out["internal/handbook/content/"+lang+"/docs/"+spec.id+".txt"] = publicCopy(data, lang)
		}
	}
	manFiles, _ := filepath.Glob(filepath.Join(root, "doc", "man", "*.1"))
	sort.Strings(manFiles)
	for _, path := range manFiles {
		// #nosec G304 -- reads repository source/doc files under the explicit root
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		lang := "en"
		if strings.HasSuffix(path, ".ru.1") {
			lang = "ru"
		}
		out["internal/handbook/content/man/"+filepath.Base(path)] = publicCopy(string(data), lang)
	}
	// Alias table.
	var ab strings.Builder
	for _, lang := range []string{"ru", "en"} {
		keys := make([]string, 0, len(gd.aliases[lang]))
		for k := range gd.aliases[lang] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ab.WriteString(lang + "\t" + k + "\t" + gd.aliases[lang][k] + "\n")
		}
	}
	out["internal/handbook/content/aliases.tsv"] = ab.String()
	return out, problems, nil
}

// stripCode removes fenced code blocks and inline code spans for jargon scan.
func stripCode(text string) string {
	var b strings.Builder
	inFence := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			b.WriteString("\n")
			continue
		}
		if inFence {
			b.WriteString("\n")
			continue
		}
		// Remove inline code spans.
		for {
			i := strings.Index(line, "`")
			if i < 0 {
				break
			}
			j := strings.Index(line[i+1:], "`")
			if j < 0 {
				break
			}
			line = line[:i] + strings.Repeat(" ", j+1) + line[i+j+2:]
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

// stripFrontMatter removes a leading YAML-like front matter block.
func stripFrontMatter(text string) string {
	if !strings.HasPrefix(text, "---\n") {
		return text
	}
	rest := text[len("---\n"):]
	if end := strings.Index(rest, "\n---\n"); end >= 0 {
		return rest[end+len("\n---\n"):]
	}
	return text
}

// validate checks generated files: jargon, parity, links, budget, inventory.
func validate(root string, gd *glossaryData, files map[string]string) []string {
	var problems []string
	headingRe := regexp.MustCompile(`^(#{1,6})\s`)
	fenceRe := regexp.MustCompile("^\\s*(`{3,}|~{3,})")
	linkRe := regexp.MustCompile(`handbook:([a-z0-9_-]+)`)
	ids := map[string]bool{}
	for _, lang := range []string{"ru", "en"} {
		for rel := range files {
			if !strings.HasPrefix(rel, "doc/handbook/"+lang+"/") || !strings.HasSuffix(rel, ".md") {
				continue
			}
			content := files[rel]
			for _, m := range regexp.MustCompile(`(?m)^id:\s*([a-z0-9_-]+)`).FindAllStringSubmatch(content, -1) {
				ids[m[1]] = true
			}
		}
	}
	for _, extra := range []string{"manual", "extensions", "extension-user-guide", "faq", "features", "readme", "roadmap", "man"} {
		ids[extra] = true
	}
	headings := map[string][]string{}
	lines := map[string]int{}
	for rel, content := range files {
		if strings.HasPrefix(rel, "internal/handbook/content/") && (internalPath.MatchString(content) || agentLink.MatchString(content)) {
			problems = append(problems, "internal reference: "+rel)
		}
		if !strings.HasPrefix(rel, "doc/handbook/") || !strings.HasSuffix(rel, ".md") {
			continue
		}
		parts := strings.Split(rel, "/")
		if len(parts) != 4 {
			continue
		}
		lang, name := parts[2], parts[3]
		n := strings.Count(content, "\n")
		lines[lang] += n
		if !generatedTopicNames[name] && n > maxAuthoredTopicLines {
			problems = append(problems, fmt.Sprintf("%s: %d lines exceeds authored topic budget %d", rel, n, maxAuthoredTopicLines))
		}
		var seq []string
		inFence := false
		for _, line := range strings.Split(content, "\n") {
			trimmed := strings.TrimSpace(line)
			if fenceRe.MatchString(trimmed) {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			if m := headingRe.FindStringSubmatch(trimmed); m != nil {
				seq = append(seq, fmt.Sprintf("%d", len(m[1])))
			}
		}
		headings[lang+"/"+name] = seq
		for _, m := range linkRe.FindAllStringSubmatch(stripCode(content), -1) {
			if !ids[m[1]] {
				problems = append(problems, fmt.Sprintf("%s: link handbook:%s target not found", rel, m[1]))
			}
		}
		if name != "90-terms.md" && !generatedTopicNames[name] {
			clean := stripFrontMatter(stripCode(content))
			for i, line := range strings.Split(clean, "\n") {
				for _, re := range gd.jargon[lang] {
					if loc := re.FindStringIndex(line); loc != nil {
						problems = append(problems, fmt.Sprintf("%s:%d: forbidden jargon %q -> normative term", rel, i+1, line[loc[0]:loc[1]]))
					}
				}
			}
		}
	}
	for _, lang := range []string{"ru", "en"} {
		if lines[lang] > maxHandbookLines {
			problems = append(problems, fmt.Sprintf("doc/handbook/%s: %d lines exceeds total handbook budget %d", lang, lines[lang], maxHandbookLines))
		}
	}
	for key, seq := range headings {
		if !strings.HasPrefix(key, "ru/") {
			continue
		}
		other := "en/" + strings.TrimPrefix(key, "ru/")
		enSeq, ok := headings[other]
		if !ok {
			problems = append(problems, fmt.Sprintf("missing EN counterpart for %s", key))
			continue
		}
		if strings.Join(seq, ",") != strings.Join(enSeq, ",") {
			problems = append(problems, fmt.Sprintf("RU/EN heading structure differs: %s vs %s", key, other))
		}
	}
	// Inventory spot checks: extracted symbols must be present in generated topics.
	all := strings.Builder{}
	for rel, content := range files {
		if strings.HasPrefix(rel, "doc/handbook/") {
			all.WriteString(content)
		}
	}
	if tools, err := extractTools(root); err == nil {
		for _, t := range tools {
			if !strings.Contains(all.String(), "`"+t+"`") {
				problems = append(problems, "inventory: tool "+t+" missing in handbook")
			}
		}
	}
	if events, err := extractEvents(root); err == nil {
		for _, ev := range events {
			if !strings.Contains(all.String(), "`"+ev+"`") {
				problems = append(problems, "inventory: event "+ev+" missing in handbook")
			}
		}
	}
	if syms, err := extractLuaAPI(root); err == nil {
		for _, s := range syms {
			if !strings.Contains(all.String(), s) {
				problems = append(problems, "inventory: Lua API symbol "+s+" missing in handbook")
			}
		}
	}
	// Required topic ids.
	for _, id := range []string{"overview", "cli", "tui", "config", "models", "permissions", "redaction", "sessions", "subagents", "tools", "mcp", "extensions-guide", "api", "index", "troubleshooting", "terms", "reference-cli", "reference-tui", "reference-config", "reference-tools", "reference-api"} {
		if !ids[id] {
			problems = append(problems, "missing required topic id: "+id)
		}
	}
	return problems
}

// contentGenSource is the fixed generated embed file.
const contentGenSource = `// File: "content_gen.go"

package handbook

import "embed"

// contentFS embeds the generated bilingual handbook content (layer-1 topics,
// layer-2 documents, man pages and the glossary alias table).
//
//go:embed content
var contentFS embed.FS

// EOF: "content_gen.go"
`

// main generates or checks the handbook content tree.
func main() {
	check := flag.Bool("check", false, "check without writing")
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	os.Exit(run(*root, *check, os.Stdout, os.Stderr))
}

// run executes one generation or check pass and returns the exit code.
func run(root string, check bool, stdout, stderr io.Writer) int {
	gd, err := parseGlossary(root)
	if err != nil {
		writeln(stderr, "handbook:", err)
		return 2
	}
	files, problems, err := desiredFiles(root, gd)
	if err != nil {
		writeln(stderr, "handbook:", err)
		return 2
	}
	problems = append(problems, validate(root, gd, files)...)

	// Every file under doc/handbook must be known.
	for _, lang := range []string{"ru", "en"} {
		matches, _ := filepath.Glob(filepath.Join(root, "doc", "handbook", lang, "*.md"))
		for _, path := range matches {
			rel := filepath.ToSlash(filepath.Join("doc/handbook", lang, filepath.Base(path)))
			if _, ok := files[rel]; !ok {
				problems = append(problems, "unexpected topic file: "+rel)
			}
		}
	}

	if check {
		for rel, content := range files {
			// #nosec G304 -- reads repository source/doc files under the explicit root
			current, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				problems = append(problems, "missing file: "+rel)
				continue
			}
			if !bytes.Equal(current, []byte(content)) {
				problems = append(problems, "stale file (run make handbook): "+rel)
			}
		}
		// Stale files in the embedded content dir.
		contentDir := filepath.Join(root, "internal", "handbook", "content")
		_ = filepath.WalkDir(contentDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if _, ok := files[rel]; !ok {
				problems = append(problems, "stale embedded file (run make handbook): "+rel)
			}
			return nil
		})
		genPath := filepath.Join(root, "internal", "handbook", "content_gen.go")
		// #nosec G304 -- reads repository source/doc files under the explicit root
		if current, err := os.ReadFile(genPath); err != nil || string(current) != contentGenSource {
			problems = append(problems, "stale file (run make handbook): internal/handbook/content_gen.go")
		}
		if len(problems) > 0 {
			sort.Strings(problems)
			for _, p := range problems {
				writeln(stderr, "handbook-check:", p)
			}
			writef(stderr, "handbook-check: FAIL (findings=%d)\n", len(problems))
			return 1
		}
		writeln(stdout, "handbook-check: ok")
		return 0
	}
	if len(problems) > 0 {
		for _, p := range problems {
			writeln(stderr, "handbook:", p)
		}
	}
	// Write generated files.
	for rel, content := range files {
		if strings.HasPrefix(rel, "doc/handbook/") && !generatedTopicNames[filepath.Base(rel)] {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		// #nosec G301 -- creates a handbook repository output directory (0755)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			writeln(stderr, "handbook:", err)
			return 2
		}
		// #nosec G306 -- writes generated handbook repository files (0644)
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			writeln(stderr, "handbook:", err)
			return 2
		}
	}
	// Remove stale files from the embedded content dir.
	contentDir := filepath.Join(root, "internal", "handbook", "content")
	var stale []string
	_ = filepath.WalkDir(contentDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if _, ok := files[rel]; !ok {
			stale = append(stale, path)
		}
		return nil
	})
	for _, path := range stale {
		_ = os.Remove(path)
	}
	// #nosec G306 -- writes generated handbook repository files (0644)
	if err := os.WriteFile(filepath.Join(root, "internal", "handbook", "content_gen.go"), []byte(contentGenSource), 0o644); err != nil {
		writeln(stderr, "handbook:", err)
		return 2
	}
	writef(stdout, "handbook: %d file(s) generated\n", len(files))
	return 0
}

// EOF: "main.go"

// writef writes formatted output ignoring a closed-pipe error defensively.
func writef(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

// writeln writes a line ignoring a closed-pipe error defensively.
func writeln(w io.Writer, args ...any) {
	if _, err := fmt.Fprintln(w, args...); err != nil {
		return
	}
}
