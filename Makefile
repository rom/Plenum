# Plenum build, test and release targets. Works on Linux and macOS.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/rom/plenum/internal/version.Version=$(VERSION) \
           -X github.com/rom/plenum/internal/version.Commit=$(shell git rev-parse --short HEAD 2>/dev/null) \
           -X github.com/rom/plenum/internal/version.Date=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)
GOFLAGS := -trimpath
export CGO_ENABLED := 0
COVERAGE_FLOOR ?= 90

.PHONY: all build web server loadtest run dev test test-race test-web coverage lint vet fmt check security clean release docker selinux

all: build

web/node_modules: web/package.json
	cd web && npm ci --no-audit --no-fund
	@touch $@

web: web/node_modules ## Build the Svelte UI into internal/webui/dist
	cd web && npx vite build

server: ## Build the server binary (embeds the last built UI)
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/plenum ./cmd/plenum

loadtest:
	go build $(GOFLAGS) -o bin/plenum-loadtest ./cmd/plenum-loadtest

build: web server loadtest

run: server ## Run with the development config
	mkdir -p data && PLENUM_ADMIN_PASSWORD=$${PLENUM_ADMIN_PASSWORD:-Change-me-now-123} ./bin/plenum serve -config config/plenum.yaml

dev: ## Backend + Vite dev server with hot reload
	@echo "Backend on :8080, UI on http://localhost:5173"
	(PLENUM_ADMIN_PASSWORD=$${PLENUM_ADMIN_PASSWORD:-Change-me-now-123} go run ./cmd/plenum serve -config config/plenum.yaml &) ; cd web && npx vite

test: ## Go unit + integration tests
	go test -count=1 ./...

test-race:
	CGO_ENABLED=1 go test -race -count=1 ./...

test-web: web/node_modules ## Frontend unit tests and type check
	cd web && npx vitest run && npx svelte-check --tsconfig ./tsconfig.json

coverage: ## Enforce the coverage floor (default 90%)
	./scripts/coverage.sh $(COVERAGE_FLOOR)

vet:
	go vet ./...

fmt:
	gofmt -w $$(git ls-files '*.go')

lint: vet
	@test -z "$$(gofmt -l $$(git ls-files '*.go'))" || (echo "gofmt needed:"; gofmt -l $$(git ls-files '*.go'); exit 1)

security: ## Static security checks (fetches tools on demand)
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
	go run github.com/securego/gosec/v2/cmd/gosec@latest -quiet -exclude-generated ./...
	cd web && npm audit --omit=dev

check: lint test-race coverage test-web ## Everything CI runs

selinux: ## Build the SELinux policy module (needs selinux-policy-devel)
	cd deploy/selinux && $(MAKE) -f /usr/share/selinux/devel/Makefile plenum.pp

docker:
	docker build --build-arg VERSION=$(VERSION) -t plenum:$(VERSION) .

release: web ## Static binaries for Linux and macOS
	for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
	  GOOS=$${t%/*} GOARCH=$${t#*/} go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o dist/plenum-$${t%/*}-$${t#*/} ./cmd/plenum; done

clean: ## Remove build outputs
	go clean
	$(RM) -r bin dist
	$(RM) coverage.out coverage.html
