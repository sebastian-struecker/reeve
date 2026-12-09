GO      ?= go
REEVE_DIR  := .
PLUGIN  := providers/claude/plugin
VERSION ?= $(shell git describe --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: check fmt fmt-check vet lint complexity deadcode vuln test test-unit validate build install release release-pr release-check

# The linters are pinned in tools/go.mod, apart from reeve's own go.mod.
TOOL := $(GO) tool -modfile=$(CURDIR)/tools/go.mod

## check: everything that must be green before every commit
check: fmt-check vet lint complexity deadcode test validate

## fmt: format the Go files and sort their imports
fmt:
	cd $(REEVE_DIR) && $(TOOL) goimports -w .

fmt-check:
	@out=$$(cd $(REEVE_DIR) && $(TOOL) goimports -l .); \
	if [ -n "$$out" ]; then echo "make fmt needed:"; echo "$$out"; exit 1; fi

vet:
	cd $(REEVE_DIR) && $(GO) vet ./...

lint:
	cd $(REEVE_DIR) && $(TOOL) staticcheck ./...

## complexity: tangled functions, deep nesting and loop idioms (.golangci.yml)
complexity:
	cd $(REEVE_DIR) && $(TOOL) golangci-lint run ./...

## deadcode: functions no binary reaches; a caller in a test doesn't count
# Only tests use the test helpers and the provider test hook, by design.
DEADCODE_ALLOW := ^internal/(testenv|testbuild|providertest)/|^internal/provider/provider\.go:.*: unreachable func: Register$$
deadcode:
	@out=$$(cd $(REEVE_DIR) && $(TOOL) deadcode ./...) || exit 1; \
	out=$$(printf '%s\n' "$$out" | grep -Ev '$(DEADCODE_ALLOW)'); \
	if [ -n "$$out" ]; then echo "dead code: delete it, or call it outside tests:"; echo "$$out"; exit 1; fi

## vuln: known vulnerabilities in the code reeve calls (needs vuln.go.dev; CI runs it)
vuln:
	cd $(REEVE_DIR) && $(TOOL) govulncheck ./...

test:
	cd $(REEVE_DIR) && $(GO) test ./...

## test-unit: the unit tests only; integration tests (testenv.Integration) skip
test-unit:
	cd $(REEVE_DIR) && $(GO) test -short ./...

# CI installs claude, so there a missing claude is an error.
validate:
	@if command -v claude >/dev/null 2>&1; then \
		claude plugin validate $(PLUGIN) && claude plugin validate .; \
	elif [ -n "$$CI" ]; then echo "claude not found: CI must validate the manifests" >&2; exit 1; \
	else echo "claude not found: skipping manifest validation"; fi

## build: the host reeve into $(DIST)/bin/reeve, its plugin folder into $(DIST)/share/reeve
DIST ?= $(CURDIR)/dist
build:
	mkdir -p "$(DIST)/bin"
	cd $(REEVE_DIR) && CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o "$(DIST)/bin/reeve" ./cmd/reeve
	cd $(REEVE_DIR) && sh scripts/share.sh "$(DIST)/share/reeve"

## install: copy the build into $(PREFIX) (default ~/.local): bin/reeve and share/reeve
# Renamed into place: a running hook never sees half a binary.
PREFIX ?= $(HOME)/.local
install: build
	mkdir -p "$(PREFIX)/bin" "$(PREFIX)/share"
	cp "$(DIST)/bin/reeve" "$(PREFIX)/bin/.reeve-new"
	mv -f "$(PREFIX)/bin/.reeve-new" "$(PREFIX)/bin/reeve"
	rm -rf "$(PREFIX)/share/.reeve-new" "$(PREFIX)/share/.reeve-old"
	cp -R "$(DIST)/share/reeve" "$(PREFIX)/share/.reeve-new"
	if [ -e "$(PREFIX)/share/reeve" ]; then mv "$(PREFIX)/share/reeve" "$(PREFIX)/share/.reeve-old"; fi
	mv "$(PREFIX)/share/.reeve-new" "$(PREFIX)/share/reeve"
	rm -rf "$(PREFIX)/share/.reeve-old"
	@echo "installed $(PREFIX)/bin/reeve"
	@found=$$(command -v reeve 2>/dev/null); \
	case "$$found" in \
	"$(PREFIX)/bin/reeve") ;; \
	"") echo "note: $(PREFIX)/bin is not on your PATH; add it, for example in ~/.zshrc:"; \
	    echo '    export PATH="$(PREFIX)/bin:$$PATH"' ;; \
	*) echo "warning: another reeve comes first on your PATH: $$found"; \
	   echo "  Put $(PREFIX)/bin before it; the plugin's hooks run the first reeve on PATH." ;; \
	esac

## release: VERSION=v1.2.3; the archives and checksums.txt into $(DIST), the formula into $(FORMULA)
# Refuses unless the plugin's version equals VERSION without the v and
# CHANGELOG.md has a heading for it.
PLATFORMS ?= darwin/amd64 darwin/arm64 linux/amd64 linux/arm64
FORMULA   ?= Formula/reeve.rb
release:
	GO="$(GO)" sh scripts/release.sh "$(VERSION)" "$(DIST)" "$(FORMULA)" $(PLATFORMS)

## release-pr: VERSION=1.2.3; the release commit on a new branch release/v1.2.3, to merge as a pull request
release-pr:
	GO="$(GO)" sh scripts/release-pr.sh "$(VERSION)" $(PLATFORMS)

## release-check: rebuild the plugin's version into $(DIST) and check Formula/reeve.rb matches it
release-check:
	GO="$(GO)" sh scripts/release-check.sh "$(DIST)" $(PLATFORMS)
