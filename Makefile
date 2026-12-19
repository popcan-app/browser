GO ?= go
FORMULA_DIR ?= ../formula

.PHONY: check check-fast lint vet test cross build fmt fuzz vuln network work formula patch-check

check: lint vet test cross build patch-check formula

check-fast:
	bash scripts/check-fast.sh

lint:
	golangci-lint run ./...
	golangci-lint fmt --diff ./...
	@for f in scripts/*.sh; do bash -n "$$f" || exit 1; done

vet:
	$(GO) vet ./...

test:
	$(GO) test -race ./...
	python3 -I -B scripts/trichrome_test.py

cross:
	GOOS=linux GOARCH=amd64 $(GO) vet ./...
	GOOS=linux GOARCH=arm64 $(GO) vet ./...

build:
	CGO_ENABLED=0 $(GO) build -trimpath -o bin/ ./cmd/...

patch-check:
	$(GO) run ./cmd/browserctl check-recipe .

fmt:
	golangci-lint fmt ./...

fuzz:
	bash scripts/fuzz.sh all $(or $(SECONDS_PER_TARGET),60)

vuln:
	$(GO) mod verify
	govulncheck ./...

network:
	$(GO) test -tags network ./...

work:
	test -f go.work || $(GO) work init . $(SIBLINGS)

formula:
	@if command -v formula >/dev/null 2>&1; then formula check "$(CURDIR)"; \
	elif [ -f "$(FORMULA_DIR)/cmd/formula/main.go" ]; then mise exec -C "$(FORMULA_DIR)" -- go run ./cmd/formula check "$(CURDIR)"; \
	else echo "formula: not installed and no checkout at $(FORMULA_DIR); clone popcan-app/formula there or set FORMULA_DIR" >&2; exit 1; fi
