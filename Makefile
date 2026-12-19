# Makefile — We Extend (we)
#
# Цели для человека и агента. Текущая среда: Linux (bash, git, make, python3,
# go); Windows — WSL/Git Bash или нативные аналоги. Цели check ничего не
# переписывают: только проверяют.

PROJECT      := we
MODULE       := github.com/azorg/we
VERSION      := $(shell cat VERSION.txt 2>/dev/null | tr -d '[:space:]')
GIT_HASH     := $(shell git rev-parse --short=7 HEAD 2>/dev/null)
VERSION_STR  := $(VERSION)$(if $(GIT_HASH),+$(GIT_HASH))
AI_RND       ?= $(HOME)/work/ai-rnd
GO           ?= go
PY           ?= python3
GO_FILES     := $(shell find . -name '*.go' -not -path './.git/*' -not -path './dist/*' 2>/dev/null)

export LC_ALL = C
.DEFAULT_GOAL := help

.PHONY: help brief check scripts-check scaffold-check go-check fmt-check fmt \
        simplify vet lint test test-race build clean idea-pdf idea-check \
        docs hooks check-external code-docrefs readme readme-check

help: ## эта справка
	@printf '%s %s (%s)\n' '$(PROJECT)' '$(VERSION_STR)' '$(MODULE)'
	@grep -E '^[a-z0-9_-]+:.*##' $(MAKEFILE_LIST) | \
		sed 's/:.*##/\t/' | column -t -s "$$(printf '\t')"

brief: ## сводка состояния для первой реплики агента
	@bash scripts/brief.sh .

check: scripts-check scaffold-check go-check idea-check ## L0/L1-проверки перед коммитом
	@echo "check: PASS ($(PROJECT) $(VERSION_STR))"

scripts-check: ## синтаксис bash-скриптов
	@for f in scripts/*.sh agents/*.sh; do bash -n "$$f"; done
	@echo "scripts-check: ok"

scaffold-check: ## каркас, ссылки, IDEA.pdf, запрещённые следы
	@bash scripts/check-scaffold.sh

go-check: ## Go-проверки (активируются при появлении .go файлов)
	@if [ -n "$(GO_FILES)" ]; then \
		$(MAKE) --no-print-directory fmt-check vet test; \
	else \
		echo "go-check: SKIP (Go-кода ещё нет: сначала IDEA, затем SPEC)"; \
	fi

fmt-check: ## формат gofmt -s без перезаписи
	@gofmt -l -s . | grep -v '^$$' >/dev/null && { echo "gofmt -s needed:" >&2; gofmt -l -s . >&2; exit 1; } || true

fmt: ## форматирование gofmt -s -w
	@gofmt -l -s -w .

simplify: ## gofmt -s -w (псевдоним fmt)
	@$(MAKE) --no-print-directory fmt

vet: ## go vet ./...
	@$(GO) vet ./...

lint: ## golangci-lint (если установлен)
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else echo "lint: SKIP (golangci-lint не установлен; обязателен в CI)"; fi

test: ## unit-тесты + реестр внешних модулей
	@$(GO) test ./...
	@$(MAKE) --no-print-directory check-external

test-race: ## тесты с детектором гонок
	@$(GO) test -race -count=1 ./...

build: ## сборка bin/we (CGO_ENABLED=0, версия+хеш в ldflags)
	@mkdir -p bin
	@CGO_ENABLED=0 $(GO) build -trimpath \
		-ldflags "-s -w -X main.version=$(VERSION_STR)" \
		-o bin/$(PROJECT) ./cmd/$(PROJECT)
	@ls -lh bin/$(PROJECT) | awk '{print ">>> bin/$(PROJECT):", $$5}'

idea-pdf: ## IDEA.md -> IDEA.pdf (производный артефакт с отпечатком)
	@$(PY) "$(AI_RND)/tools/build_features.py" --profile idea \
		--src $(CURDIR)/IDEA.md --out $(CURDIR)/IDEA.pdf

idea-check: ## IDEA↔SPEC (после появления doc/SPEC/SPEC.md)
	@if [ -f doc/SPEC/SPEC.md ]; then \
		$(PY) "$(AI_RND)/tools/idea_check.py" --check --root .; \
	else \
		echo "idea-check: SKIP (doc/SPEC/SPEC.md ещё не создан — следующий шаг)"; \
	fi

check-external: ## реестр внешних модулей pkg/EXTERNAL.md
	@bash scripts/check-external.sh

code-docrefs: ## в коде нет ссылок на doc/ai
	@bash scripts/code-docrefs.sh

readme: ## сгенерировать README пакетов из go doc (после появления пакетов)
	@if [ -x "$(AI_RND)/bin/godocmd" ]; then \
		"$(AI_RND)/bin/godocmd" -all -outdir . -links relative; \
	else echo "readme: SKIP (нет $(AI_RND)/bin/godocmd)"; fi

readme-check: ## гейт README пакетов
	@if [ -x "$(AI_RND)/bin/godocmd" ]; then \
		"$(AI_RND)/bin/godocmd" -all -outdir . -links relative -check; \
	else echo "readme-check: SKIP (нет $(AI_RND)/bin/godocmd)"; fi

docs: ## релизные документы (TXT/ODT/PDF) — после наполнения doc/release
	@bash scripts/build-docs.sh

hooks: ## установить git-хуки (.githooks)
	@bash scripts/install-hooks.sh

clean: ## очистить артефакты сборки
	@rm -rf bin dist
