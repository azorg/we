# Makefile — We Extend (we)
#
# Targets for humans and agents. Current environment: Linux (bash, git, make,
# python3, go); Windows — WSL/Git Bash or native equivalents. Check targets
# never rewrite sources: they only validate.

PROJECT      := we
MODULE       := github.com/azorg/we
VERSION      := $(shell cat VERSION.txt 2>/dev/null | tr -d '[:space:]')
GIT_HASH     := $(shell git rev-parse --short=7 HEAD 2>/dev/null)
VERSION_STR  := $(VERSION)$(if $(GIT_HASH),+$(GIT_HASH))
BUILD_TIME   ?= $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
AI_RND       ?= ../ai-rnd
READMES      ?= $(AI_RND)/tools/readme-txt.sh
GO           ?= go
PY           ?= python3
SBOM_OUT     ?= dist/sbom.json
REGRESSIONS  ?= doc/ai/quality/KNOWN-REGRESSIONS.tsv
GO_FILES     := $(shell find . -name '*.go' -not -path './.git/*' -not -path './dist/*' 2>/dev/null)

# Install layout (FHS, `make install`/`make uninstall`, root only).
PREFIX           ?= /usr/local
DESTDIR          ?=
comma            := ,
INSTALL          ?= install
INSTALL_PROG     ?= $(INSTALL) -m 0755
INSTALL_DATA     ?= $(INSTALL) -m 0644
BINDIR           ?= $(DESTDIR)$(PREFIX)/bin
DATADIR          ?= $(DESTDIR)$(PREFIX)/share/$(PROJECT)
MCPDIR           ?= $(DATADIR)/mcp
MANDIR           ?= $(DESTDIR)$(PREFIX)/share/man/man1
DOCDIR           ?= $(DESTDIR)$(PREFIX)/share/doc/$(PROJECT)
MCP_BINS         := $(PROJECT)-mcp-firefox $(PROJECT)-mcp-chromium
EXTENSIONS       := $(sort $(patsubst %/,%,$(wildcard extensions/*/)))
SKILLS           := $(sort $(patsubst %/,%,$(wildcard .agents/skills/*/)))
MAN_PAGES        := $(sort $(wildcard doc/man/*.1))
DOC_FILES        := README.md README.en.md FAQ.md FEATURES.md IDEA.md LICENSE
MANUAL_FILES     := $(sort $(wildcard doc/manual/*.md))

export LC_ALL = C
.DEFAULT_GOAL := build

.PHONY: help brief check backlog-check lessons-check doc-ids-check doc-ids-fix doc-ids-suggest scripts-check scaffold-check man-check go-check fmt-check fmt tags-check \
        simplify vet lint test test-race coverage-check build build-windows windows-check wine-smoke \
        clean idea-pdf idea-check features-pdf \
        build-redact \
        build-mcp-firefox test-mcp-firefox build-mcp-chromium test-mcp-chromium \
        build-minillm test-minillm \
        docs hooks check-external code-docrefs blanklines-check readme readme-check \
        confdocs confdocs-check handbook handbook-check parity debt-check trace trace-check arch-check code-docrefs sast-gate itest tui-pty-check cli-pty-check tui-tmux-check e2e-matrix-check commands-check command-map-check config-coverage-check docs-i18n-check glossary-check norm-map-check sbom sbom-check regressions-check agent-review-check release-check pre-release-check index index-check index-test secdev-check safe-go-scan coverage-check fuzz-smoke config-matrix-check textual-toolcall-check gosec-check govulncheck-check \
        install uninstall root-check redact-corpus-check

help: ## show this help
	@printf '%s %s (%s)\n' '$(PROJECT)' '$(VERSION_STR)' '$(MODULE)'
	@awk 'BEGIN { FS = ":.*## " } /^[a-z0-9_-]+:.*## / { printf "  %-18s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

brief: ## state summary for the agent's first reply
	@bash scripts/brief.sh .

.PHONY: ai-docs-check
ai-docs-check: ## verify numbered work documents and closure evidence (SKIP without ai-rnd)
	@if [ -f "$(AI_RND)/tools/ai_docs_check.py" ]; then \
		$(PY) "$(AI_RND)/tools/ai_docs_check.py" --root .; \
	else echo "ai-docs-check: SKIP (ai-rnd ai_docs_check.py not found)"; fi

check: ai-docs-check lua-check scripts-check scaffold-check man-check confdocs-check handbook-check commands-check command-map-check config-coverage-check docs-i18n-check glossary-check norm-map-check regressions-check agent-review-check parity debt-check backlog-check lessons-check doc-ids-check trace-check arch-check code-docrefs blanklines-check tags-check sast-gate secdev-check safe-go-scan index-check index-test go-check coverage-check idea-check config-matrix-check textual-toolcall-check fuzz-smoke tui-pty-check cli-pty-check tui-tmux-check tui-width-check readme-check lint gosec-check govulncheck-check ## L0/L1 checks before commit
	@echo "check: PASS ($(PROJECT) $(VERSION_STR))"

scripts-check: ## bash syntax check for scripts
	@bash scripts/test-brief.sh
	@bash scripts/test-coord.sh
	@bash scripts/test-wine-smoke.sh
	@$(PY) scripts/test-install-lua-extensions.py
	@for f in scripts/*.sh agents/*.sh; do bash -n "$$f"; done
	@echo "scripts-check: ok"

scaffold-check: ## scaffold, links, IDEA.pdf fingerprint, version match
	@bash scripts/check-scaffold.sh

man-check: ## man pages RU+EN presence and structure check
	@bash scripts/check-man.sh .

confdocs: ## regenerate YAML comments from Go doc comments
	@$(GO) run ./tools/confdocs -out internal/config/docs_gen.go

confdocs-check: ## verify YAML comment docs match Go doc comments
	@$(GO) run ./tools/confdocs -check -out internal/config/docs_gen.go

handbook: ## regenerate embedded handbook reference topics and content tree
	@$(GO) run ./tools/handbook -root .

handbook-check: ## verify embedded handbook freshness, terminology, parity, links and inventory
	@$(GO) run ./tools/handbook -root . -check

parity: ## parity matrix gate (AC-COMPAT-001: classified rows, no open items)
	@bash scripts/parity-check.sh --root .

commands-check: ## TUI command registry vs SPEC-V/manual/man/help golden
	@bash scripts/commands-check.sh .

command-map-check: ## SPEC-W drift gate: command trees, W-BIND structs, get/set verb rejection
	@$(GO) test ./internal/cmd ./internal/tui -run 'TestCommandMap|TestFileCommandsRejectGetSetVerbs|TestRedactionPolicyGrammarRejectsVerbs' -count=1

config-coverage-check: ## config option accessibility gate (INV-CFG-002, W-REQ-14): leaves, completion, operations, live matrix
	@$(GO) test ./internal/config ./internal/cmd ./internal/tui -run 'TestConfigCoverage' -count=1
	@$(GO) run ./tools/configcoverage -root .

docs-i18n-check: ## RU/EN docs pairs, structure, fences/tables/keys/links
	@bash scripts/check-docs-i18n.sh --root .

glossary-check: ## RU/EN glossary: forbidden jargon gate + negative self-test
	@$(PY) scripts/check-glossary.py --root . --self-test

norm-map-check: ## applicability matrix of external norms (SPEC-J, NORM-MAP.tsv)
	@$(PY) scripts/check-norm-map.py --self-test
	@$(PY) scripts/check-norm-map.py --root .

debt-check: ## technical debt registry gate (REGULATION 5.7; SKIP without ai-rnd tool)
	@if [ -f "$(AI_RND)/tools/debt_check.py" ]; then \
		$(PY) "$(AI_RND)/tools/debt_check.py" --check --root .; \
	else echo "debt-check: SKIP (ai-rnd debt_check.py not found)"; fi

backlog-check: ## backlog registry gate (BL-NNNN; SKIP without ai-rnd tool)
	@if [ -d doc/ai/backlog ]; then \
		if [ -f "$(AI_RND)/tools/backlog_check.py" ]; then \
			$(PY) "$(AI_RND)/tools/backlog_check.py" --check --root .; \
		else echo "backlog-check: SKIP (ai-rnd backlog_check.py not found)"; fi; \
	else echo "backlog-check: SKIP (no doc/ai/backlog)"; fi

lessons-check: ## lessons registry gate (LESSON-NNNN; REGULATION 8.1a; SKIP without tool)
	@if [ -d doc/ai/lessons ]; then \
		if [ -f "$(AI_RND)/tools/lessons_check.py" ]; then \
			$(PY) "$(AI_RND)/tools/lessons_check.py" --check --root .; \
		else echo "lessons-check: SKIP (ai-rnd lessons_check.py not found)"; fi; \
	else echo "lessons-check: SKIP (no doc/ai/lessons)"; fi

doc-ids-check: ## strict document IDs gate (PREFIX-NNNN; REGULATION 4.2.1)
	@if [ -d doc/ai ]; then \
		if [ -f "$(AI_RND)/tools/doc_ids.py" ]; then \
			$(PY) "$(AI_RND)/tools/doc_ids.py" --check --root . --baseline doc/ai/quality/DOC-IDS.tsv; \
		else echo "doc-ids-check: SKIP (ai-rnd doc_ids.py not found)"; fi; \
	else echo "doc-ids-check: SKIP (no doc/ai)"; fi

doc-ids-fix: ## fix unambiguous document ID references (manual)
	@if [ -d doc/ai ] && [ -f "$(AI_RND)/tools/doc_ids.py" ]; then \
		$(PY) "$(AI_RND)/tools/doc_ids.py" --fix --root .; \
	else echo "doc-ids-fix: SKIP"; fi

doc-ids-suggest: ## list suspicious bare document numbers
	@if [ -d doc/ai ] && [ -f "$(AI_RND)/tools/doc_ids.py" ]; then \
		$(PY) "$(AI_RND)/tools/doc_ids.py" --suggest --root .; \
	else echo "doc-ids-suggest: SKIP"; fi

go-check: ## Go checks (activate when .go files appear)
	@if [ -n "$(GO_FILES)" ]; then \
		$(MAKE) --no-print-directory fmt-check vet test test-mcp-firefox test-mcp-chromium; \
	else \
		echo "go-check: SKIP (no Go code yet: IDEA first, then SPEC)"; \
	fi


tags-check: ## JSON/YAML struct tag naming gate (CODING-STANDARD §8.6)
	@$(GO) run ./tools/tagcheck -root .
fmt-check: ## gofmt -s check without rewriting
	@gofmt -l -s . | grep -v '^\./dist/' | grep -v '^dist/' | grep -v '^$$' >/dev/null && { echo "gofmt -s needed:" >&2; gofmt -l -s . | grep -v '^\./dist/' | grep -v '^dist/' >&2; exit 1; } || true

fmt: ## format with gofmt -s -w
	@gofmt -l -s -w .

simplify: ## gofmt -s -w (alias of fmt)
	@$(MAKE) --no-print-directory fmt

vet: ## run go vet ./...
	@$(GO) vet ./...

lint: ## run golangci-lint if installed
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else echo "lint: SKIP (golangci-lint not installed; required in CI)"; fi

gosec-check: ## run gosec with required rule/justification annotations if installed
	@if command -v gosec >/dev/null 2>&1; then \
		gosec -quiet -nosec-require-justification -nosec-require-rules -exclude-dir=dist ./... && echo "gosec-check: ok"; \
	else echo "gosec-check: SKIP (gosec not installed; required in CI)"; fi

govulncheck-check: ## run govulncheck if installed
	@if command -v govulncheck >/dev/null 2>&1; then \
		govulncheck ./...; \
	else echo "govulncheck-check: SKIP (govulncheck not installed; required in CI)"; fi

test: ## unit tests + external modules registry check
	@$(GO) test ./...
	@$(MAKE) --no-print-directory check-external

test-race: ## tests with the race detector
	@$(GO) test -race -count=1 ./...

coverage-check: ## coverage gate: >=80% per package or TD baseline, strict result checks (REQ-TEST-011)
	@mkdir -p build/coverage
	@set -e; pkgs=$$($(GO) list ./... | grep -v '/e2e$$'); \
		$(GO) test -covermode=count -coverprofile=build/coverage/coverage.out -count=1 $$pkgs
	@$(GO) run ./tools/coveragegate -profile build/coverage/coverage.out \
		-baseline doc/ai/quality/COVERAGE-BASELINE.tsv -threshold 80 \
		-report build/coverage/report.tsv

fuzz-smoke: ## short fuzz smoke for parsers, state machines and line editor (TD-004)
	@set -e; for spec in ./internal/config:FuzzConfigLoad ./internal/config:FuzzWizardSubmit ./internal/cliui:FuzzLineEditorHandleKey ./pkg/menu:FuzzResolve ./internal/session:FuzzSessionImport ./pkg/ext:FuzzManifestAndFrontmatter ./internal/llm:FuzzTextualToolCallNormalize ./pkg/latex:FuzzRender ./redact/cli:FuzzDictionaryParse ./redact/cli:FuzzParseArgs; do \
		pkg=$${spec%%:*}; fn=$${spec##*:}; \
		echo "fuzz-smoke: $$fn"; \
		$(GO) test -run=^$$ -fuzz=$$fn -fuzztime=1s $$pkg >/dev/null || { echo "fuzz-smoke: FAIL $$fn" >&2; exit 1; }; \
	done; echo "fuzz-smoke: ok (10 targets)"

redact-corpus-check: ## redact synthetic document corpus tests
	@$(GO) test ./redact/cli -run Corpus -count=1

config-matrix-check: ## verify TD-004 configuration test coverage matrix
	@bash scripts/check-config-test-matrix.sh .

textual-toolcall-check: ## verify textual tool-call class matrix and single normalizer gate
	@bash scripts/check-textual-toolcall-matrix.sh .
	@bash scripts/check-textual-toolcall-single-normalizer.sh .

.PHONY: windows-linux-acceptance
windows-linux-acceptance: ## run mandatory Linux and Wine acceptance with evidence
	@bash scripts/windows-linux-acceptance.sh

.PHONY: windows-test-build
windows-test-build: build-windows ## cross-compile Windows test binaries without running them
	@bash scripts/windows-test-build.sh "$(GO)"

.PHONY: wine-tui-check
wine-tui-check: build-windows ## exercise the Wine TUI in an isolated tmux terminal
	@$(PY) scripts/wine-tui-smoke.py

windows-check: build-windows windows-test-build wine-smoke wine-tui-check ## Windows cross-build, test compilation and optional Wine smoke
	@echo "windows-check: done"

build-linux-arm64: ## cross-build bin/we-linux-arm64 (Linux arm64, CGO_ENABLED=0)
	@mkdir -p bin
	@CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath \
		-ldflags "-s -w -X $(MODULE)/version.Version=$(VERSION) -X $(MODULE)/version.GitHash=$(GIT_HASH) -X $(MODULE)/version.BuildTime=$(BUILD_TIME)" \
		-o bin/$(PROJECT)-linux-arm64 ./cmd/$(PROJECT)
	@ls -lh bin/$(PROJECT)-linux-arm64 | awk '{print ">>> bin/$(PROJECT)-linux-arm64:", $$5}'

build-windows: ## cross-build bin/we.exe and bin/redact.exe (Windows amd64, CGO_ENABLED=0)
	@mkdir -p bin
	@CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath \
		-ldflags "-s -w -X $(MODULE)/version.Version=$(VERSION) -X $(MODULE)/version.GitHash=$(GIT_HASH) -X $(MODULE)/version.BuildTime=$(BUILD_TIME)" \
		-o bin/$(PROJECT).exe ./windows/cmd/$(PROJECT)
	@ls -lh bin/$(PROJECT).exe | awk '{print ">>> bin/$(PROJECT).exe:", $$5}'
	@CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath \
		-ldflags "-s -w -X $(MODULE)/version.Version=$(VERSION) -X $(MODULE)/version.GitHash=$(GIT_HASH) -X $(MODULE)/version.BuildTime=$(BUILD_TIME)" \
		-o bin/redact.exe ./cmd/redact
	@ls -lh bin/redact.exe | awk '{print ">>> bin/redact.exe:", $$5}'

wine-smoke: ## run Windows CLI smoke under Wine (optional special target; SKIP when wine is absent)
	@bash scripts/wine-smoke.sh .
	@WE_WINE_SMOKE=1 $(GO) test ./windows/cmd/we -run TestWindowsWineSmoke -count=1

tui-pty-check: build ## TUI PTY smoke test (start/help/hotkeys/model/redaction/resize/quit)
	@$(PY) scripts/tui-pty-test.py --bin bin/$(PROJECT)

cli-pty-check: build ## CLI PTY test (hidden secret prompt, no echo, saved credential)
	@$(PY) scripts/cli-pty-test.py --bin bin/$(PROJECT)

tui-tmux-check: build ## TUI tmux checks (80x24 layout/wrap/cursor/autocomplete/scrollbar/pi parity)
	@$(PY) scripts/tui-tmux-test.py --bin bin/$(PROJECT) --out build/tui-tmux

tui-width-check: ## Real terminal emulator grapheme width matrix (Xvfb/dbus optional, SKIP when absent)
	@if command -v xvfb-run >/dev/null 2>&1 && command -v dbus-run-session >/dev/null 2>&1; then \
		LC_ALL=C.UTF-8 LANG=C.UTF-8 xvfb-run -a dbus-run-session -- $(PY) scripts/tui-width-matrix.py; \
	elif [ -n "$DISPLAY" ]; then \
		LC_ALL=C.UTF-8 LANG=C.UTF-8 $(PY) scripts/tui-width-matrix.py; \
	else \
		echo "tui-width-check: SKIP (no DISPLAY/Xvfb/dbus)"; \
	fi

ext-pilot-check: build ## Extension authoring pilot (12 tasks, RU/EN, all runtimes)
	@WE_BIN=bin/$(PROJECT) bash scripts/ext-pilot.sh

e2e-matrix-check: build ## E2E matrix against real binary (mock providers/MCP/TUI)
	@WE_E2E_BIN=$(CURDIR)/bin/$(PROJECT) WE_E2E_OUT=$(CURDIR)/build/e2e $(GO) test ./e2e -count=1

build: ## build bin/we (CGO_ENABLED=0, version+hash in ldflags)
	@mkdir -p bin
	@CGO_ENABLED=0 $(GO) build -trimpath \
		-ldflags "-s -w \
		-X $(MODULE)/version.Version=$(VERSION) \
		-X $(MODULE)/version.GitHash=$(GIT_HASH) \
		-X $(MODULE)/version.BuildTime=$(BUILD_TIME)" \
		-o bin/$(PROJECT) ./cmd/$(PROJECT)
	@ls -lh bin/$(PROJECT) | awk '{print ">>> bin/$(PROJECT):", $$5}'

build-redact: ## build bin/redact (CGO_ENABLED=0, version+hash in ldflags)
	@mkdir -p bin
	@CGO_ENABLED=0 $(GO) build -trimpath \
		-ldflags "-s -w \
		-X $(MODULE)/version.Version=$(VERSION) \
		-X $(MODULE)/version.GitHash=$(GIT_HASH) \
		-X $(MODULE)/version.BuildTime=$(BUILD_TIME)" \
		-o bin/redact ./cmd/redact
	@ls -lh bin/redact | awk '{print ">>> bin/redact:", $$5}'

build-mcp-firefox: ## build external bin/we-mcp-firefox (separate Go module)
	@mkdir -p bin
	@cd mcp/we-mcp-firefox && CGO_ENABLED=0 $(GO) build -trimpath \
		-ldflags "-s -w -X main.buildVersion=$(VERSION)+$(GIT_HASH)" \
		-o ../../bin/$(PROJECT)-mcp-firefox .
	@ls -lh bin/$(PROJECT)-mcp-firefox | awk '{print ">>> bin/$(PROJECT)-mcp-firefox:", $$5}'

test-mcp-firefox: ## unit tests of external we-mcp-firefox module
	@cd mcp/we-mcp-firefox && $(GO) vet ./... && $(GO) test ./... -count=1

build-mcp-chromium: ## build external bin/we-mcp-chromium (separate Go module)
	@mkdir -p bin
	@cd mcp/we-mcp-chromium && CGO_ENABLED=0 $(GO) build -trimpath \
		-ldflags "-s -w -X main.buildVersion=$(VERSION)+$(GIT_HASH)" \
		-o ../../bin/$(PROJECT)-mcp-chromium .
	@ls -lh bin/$(PROJECT)-mcp-chromium | awk '{print ">>> bin/$(PROJECT)-mcp-chromium:", $$5}'

test-mcp-chromium: ## unit tests of external we-mcp-chromium module
	@cd mcp/we-mcp-chromium && $(GO) vet ./... && $(GO) test ./... -count=1

# we-minillm is a Linux-only separate Go module: its GGUF backend (golem) uses
# syscall.Munmap and purego.Dlopen, so it is not part of build-windows.
build-minillm: ## build external bin/we-minillm (separate Go module, Linux only)
	@mkdir -p bin
	@cd minillm && CGO_ENABLED=0 $(GO) build -trimpath \
		-ldflags "-s -w -X main.buildVersion=$(VERSION)+$(GIT_HASH)" \
		-o ../bin/$(PROJECT)-minillm ./cmd/we-minillm
	@ls -lh bin/$(PROJECT)-minillm | awk '{print ">>> bin/$(PROJECT)-minillm:", $$5}'

test-minillm: ## unit tests of external we-minillm module (Linux only)
	@cd minillm && $(GO) vet ./... && $(GO) test ./... -count=1

idea-pdf: ## generate IDEA.pdf from IDEA.md (version from VERSION.txt, SHA-256 stamp)
	@$(PY) tools/build_idea_pdf.py --profile idea

features-pdf: ## generate FEATURES.pdf from FEATURES.md (SHA-256 stamp)
	@$(PY) tools/build_idea_pdf.py --profile features

idea-check: ## check IDEA↔SPEC consistency (SKIP without ai-rnd tool)
	@if [ -f doc/SPEC/SPEC.md ] && [ -f "$(AI_RND)/tools/idea_check.py" ]; then \
		$(PY) "$(AI_RND)/tools/idea_check.py" --check --root .; \
	elif [ ! -f doc/SPEC/SPEC.md ]; then \
		echo "idea-check: SKIP (doc/SPEC/SPEC.md not created yet - next step)"; \
	else \
		echo "idea-check: SKIP (ai-rnd idea_check.py not found)"; \
	fi

check-external: ## check external modules registry pkg/EXTERNAL.md
	@bash scripts/check-external.sh

code-docrefs: ## check that product code has no doc/ai references
	@bash scripts/code-docrefs.sh

blanklines-check: ## blank line before documented top-level/struct/interface declarations
	@$(GO) run ./tools/blanklines -root .

arch-check: ## architecture boundary gate (doc/ai/quality/ARCH-RULES.tsv)
	@bash scripts/arch-check.sh

sast-gate: ## secret scan and SAST baseline gate
	@bash scripts/sast-gate.sh

# index - code and documentation index for agents (internal/idxmaps, we idx):
# static maps doc/ai/index/{PACKAGES,DOCS}.txt - in git.
index: ## rebuild static index maps (doc/ai/index, indexmaps)
	@$(GO) run ./tools/indexmaps -root . -write

index-check: ## verify static index maps match the tree (no writes; indexmaps)
	@$(GO) run ./tools/indexmaps -root .

index-test: ## workspace index facade packages unit tests
	@$(GO) test ./internal/idxsvc ./internal/idxbroker ./internal/idxstore ./internal/idxmaps

secdev-check: ## secure development artifacts, checklist and skills gate
	@$(PY) scripts/secdev-check.py --root .

safe-go-scan: ## Go secure development detectors with baseline ratchet
	@$(PY) tools/safe_go_scan.py --self-test
	@$(PY) tools/safe_go_scan.py --root . --gate --baseline=doc/ai/quality/SAFE-GO-BASELINE.tsv

itest: ## integration suite runner (SKIP when no tests/itest/<suite>.sh)
	@bash scripts/itest.sh

trace: ## regenerate doc/SPEC/TRACE.tsv from TRACE-MAP.tsv and SPEC IDs
	@$(GO) run ./tools/spectrace -root . -write

trace-check: ## verify TRACE-MAP coverage and generated TRACE.tsv
	@$(GO) run ./tools/spectrace -root . -check

LUA_DIRS := $(sort $(dir $(wildcard extensions/*/*.lua)))
.PHONY: lua-readme lua-readme-check lua-test lua-skill-check lua-api-check lua-check
lua-readme: ## Generate Lua extension documentation
	@set -e; for d in $(LUA_DIRS); do $(GO) run ./tools/luadoc "$$d"; done

lua-readme-check: ## Check Lua extension documentation without writing
	@set -e; for d in $(LUA_DIRS); do $(GO) run ./tools/luadoc -check "$$d"; done

lua-test: ## Run isolated Lua extension unit tests
	@set -e; for d in $(LUA_DIRS); do $(GO) run ./tools/luatest "$$d"; done

lua-skill-check: ## Check Lua skill inventory against extracted Lua API and events (REQ-EXT-071)
	@$(GO) run ./tools/luaskill -root .

lua-api-check: ## Compare the live Lua API with SPEC-X, skill and bilingual reference
	$(GO) test -count=1 -run ^TestLuaAPISpec ./pkg/ext

lua-check: lua-api-check lua-skill-check lua-readme-check lua-test ## Check Lua extensions, skill and tooling
	$(GO) test ./internal/luadoc ./internal/extapi ./tools/luatest ./tools/luaskill

readme: lua-readme ## generate package READMEs (README.md + README.txt) from go doc
	@if [ -x "$(AI_RND)/bin/godocmd" ]; then \
		"$(AI_RND)/bin/godocmd" -all -outdir . -links relative; \
	else echo "readme: SKIP (no $(AI_RND)/bin/godocmd)"; fi
	@if [ -f "$(READMES)" ]; then bash "$(READMES)" .; \
	else echo "readme: SKIP (no $(READMES))"; fi

readme-check: lua-readme-check ## package README gate (README.md + README.txt)
	@if [ -x "$(AI_RND)/bin/godocmd" ]; then \
		"$(AI_RND)/bin/godocmd" -all -outdir . -links relative -check; \
	else echo "readme-check: SKIP (no $(AI_RND)/bin/godocmd)"; fi
	@if [ -f "$(READMES)" ]; then bash "$(READMES)" --check .; \
	else echo "readme-check: SKIP (no $(READMES))"; fi

docs: ## release documents (TXT/ODT/PDF) and man pages RU/EN
	@bash scripts/build-docs.sh
	@if [ -d doc/man ] && [ -d dist/docs/$(VERSION) ]; then \
		mkdir -p dist/docs/$(VERSION)/man && cp doc/man/*.1 dist/docs/$(VERSION)/man/; \
		echo "man pages copied: dist/docs/$(VERSION)/man"; \
	fi

sbom: ## generate deterministic SBOM (CycloneDX-like JSON, dist/sbom.json)
	@$(PY) scripts/sbom.py --self-test
	@$(PY) scripts/sbom.py --root . --out $(SBOM_OUT)

sbom-check: ## verify SBOM freshness (dist/sbom.json)
	@$(PY) scripts/sbom.py --self-test
	@$(PY) scripts/sbom.py --root . --out $(SBOM_OUT) --check

agent-review-check: ## self-test for agent review record checker
	@$(PY) scripts/check-agent-review.py --self-test

regressions-check: ## known regressions registry gate (SPEC-M)
	@$(PY) scripts/check-regressions.py --self-test
	@if [ -f "$(REGRESSIONS)" ]; then \
		$(PY) scripts/check-regressions.py --check "$(REGRESSIONS)"; \
	else echo "regressions-check: FAIL: no $(REGRESSIONS)" >&2; exit 1; fi

release-check: check sbom-check regressions-check agent-review-check ## pre-flight release checks
	@echo "release-check: ok ($(VERSION_STR))"

pre-release-check: ## run all pre-release repository checks (CI + release)
	@echo "pre-release-check: sbom"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory sbom
	@echo "pre-release-check: release-check"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory release-check
	@echo "pre-release-check: test-race"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory test-race
	@echo "pre-release-check: e2e-matrix-check"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory e2e-matrix-check
	@echo "pre-release-check: redact-corpus-check"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory redact-corpus-check
	@echo "pre-release-check: ext-pilot-check"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory ext-pilot-check
	@echo "pre-release-check: check-external"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory check-external
	@echo "pre-release-check: itest"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory itest
	@echo "pre-release-check: minillm build and tests"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory build-minillm
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory test-minillm
	@echo "pre-release-check: firefox-tag tests"
	@$(GO) test -count=1 -tags we_firefox_mcp ./internal/firefox ./internal/cmd
	@echo "pre-release-check: extra fuzz smoke"
	@$(GO) test -run=^$$ -fuzz=FuzzRender -fuzztime=1s ./pkg/mermaid
	@$(GO) test -run=^$$ -fuzz=FuzzLoadLibrary -fuzztime=1s ./pkg/redact/detect
	@$(GO) test -run=^$$ -fuzz=FuzzMaskRoundTrip -fuzztime=1s ./pkg/redact
	@echo "pre-release-check: windows-check"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory windows-check
	@echo "pre-release-check: build-linux-arm64"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory build-linux-arm64
	@echo "pre-release-check: build-redact"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory build-redact
	@echo "pre-release-check: docs"
	@PATH="$(CURDIR)/bin:$$PATH" $(MAKE) --no-print-directory docs
	@echo "pre-release-check: ok ($(VERSION_STR))"

hooks: ## install git hooks (.githooks)
	@bash scripts/install-hooks.sh

root-check: ## require root (uid 0) for install/uninstall
	@if [ "$$(id -u)" -ne 0 ]; then \
		echo "root-check: root privileges required (uid 0); run with sudo" >&2; \
		exit 1; \
	fi

.PHONY: install-lua-extensions
install-lua-extensions: build ## install or update user Lua extensions and RU/EN Piper voices (no sudo)
	@$(PY) scripts/install-lua-extensions.py bin/$(PROJECT)

install: root-check build build-redact build-minillm build-mcp-firefox build-mcp-chromium ## install we, redact, we-minillm, MCP servers, extensions, skills, man pages, docs (root)
	@if [ "$$(id -u)" -ne 0 ]; then \
		echo "install: root privileges required (uid 0); run with sudo" >&2; \
		exit 1; \
	fi
	@$(INSTALL) -d "$(BINDIR)" "$(MCPDIR)" "$(DATADIR)/extensions" "$(DATADIR)/skills" \
		"$(MANDIR)" "$(DOCDIR)/manual"
	@$(INSTALL_PROG) bin/$(PROJECT) "$(BINDIR)/$(PROJECT)"
	@$(INSTALL_PROG) bin/redact "$(BINDIR)/redact"
	@$(INSTALL_PROG) bin/$(PROJECT)-minillm "$(BINDIR)/$(PROJECT)-minillm"
	@for b in $(MCP_BINS); do \
		$(INSTALL_PROG) "bin/$$b" "$(MCPDIR)/$$b"; \
	done
	@for d in $(EXTENSIONS); do \
		rm -rf "$(DATADIR)/extensions/$$(basename $$d)"; \
		cp -R "$$d" "$(DATADIR)/extensions/"; \
		echo "installed extension: $$(basename $$d)"; \
	done
	@for d in $(SKILLS); do \
		rm -rf "$(DATADIR)/skills/$$(basename $$d)"; \
		cp -R "$$d" "$(DATADIR)/skills/"; \
		echo "installed skill: $$(basename $$d)"; \
	done
	@$(INSTALL_DATA) $(MAN_PAGES) "$(MANDIR)/"
	@$(INSTALL_DATA) $(DOC_FILES) "$(DOCDIR)/"
	@$(INSTALL_DATA) $(MANUAL_FILES) "$(DOCDIR)/manual/"
	@echo "install: ok (prefix $(PREFIX)$(if $(strip $(DESTDIR)),$(comma) destdir $(DESTDIR)))"

uninstall: root-check ## remove installed we files (root)
	@if [ "$$(id -u)" -ne 0 ]; then \
		echo "uninstall: root privileges required (uid 0); run with sudo" >&2; \
		exit 1; \
	fi
	@rm -f "$(BINDIR)/$(PROJECT)"
	@rm -f "$(BINDIR)/redact"
	@rm -f "$(BINDIR)/$(PROJECT)-minillm"
	@for b in $(MCP_BINS); do rm -f "$(MCPDIR)/$$b"; done
	@rmdir "$(MCPDIR)" 2>/dev/null || true
	@for d in $(EXTENSIONS); do rm -rf "$(DATADIR)/extensions/$$(basename $$d)"; done
	@for d in $(SKILLS); do rm -rf "$(DATADIR)/skills/$$(basename $$d)"; done
	@rmdir "$(DATADIR)/extensions" "$(DATADIR)/skills" 2>/dev/null || true
	@rm -f $(addprefix $(MANDIR)/,$(notdir $(MAN_PAGES)))
	@rm -f $(addprefix $(DOCDIR)/,$(notdir $(DOC_FILES)))
	@rm -f $(addprefix $(DOCDIR)/manual/,$(notdir $(MANUAL_FILES)))
	@rmdir "$(DOCDIR)/manual" "$(DOCDIR)" "$(DATADIR)" 2>/dev/null || true
	@echo "uninstall: ok (prefix $(PREFIX)$(if $(strip $(DESTDIR)),$(comma) destdir $(DESTDIR)))"

clean: ## remove build artifacts
	@rm -rf bin dist
