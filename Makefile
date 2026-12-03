# Plenum — common tasks. Run `make help`.
SHELL       := /bin/sh
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS     := -s -w -X main.version=$(VERSION)
GOFLAGS     := -trimpath
BIN         := bin
COVER_FLOOR ?= 90
IMAGE       ?= plenum:$(VERSION)

.DEFAULT_GOAL := help

help: ## Show this help
	@awk 'BEGIN{FS=":.*## "} /^[a-zA-Z_-]+:.*## /{printf "  \033[36m%-13s\033[0m %s\n",$$1,$$2}' $(MAKEFILE_LIST)

web: ## Build the web app into web/dist (embedded in the binary)
	cd web && npm ci --no-audit --no-fund && npm run build

build: ## Build bin/plenum and bin/plenum-loadtest (static, CGO disabled)
	@mkdir -p $(BIN)
	CGO_ENABLED=0 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN)/plenum ./cmd/plenum
	CGO_ENABLED=0 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN)/plenum-loadtest ./cmd/plenum-loadtest

all: web build ## Build web app and binaries

test: ## Run Go tests
	go test ./...

test-race: ## Run Go tests with the race detector
	CGO_ENABLED=1 go test -race ./...

test-web: ## Run frontend unit tests with coverage thresholds
	cd web && npm run coverage

cover: ## Go coverage with floor (COVER_FLOOR, default 90)
	COVER_FLOOR=$(COVER_FLOOR) scripts/coverage.sh

fuzz: ## Run every Go fuzz target briefly (FUZZTIME, default 10s)
	@for pkg in $$(go list ./...); do \
	  for f in $$(go test -list '^Fuzz' $$pkg 2>/dev/null | grep '^Fuzz'); do \
	    echo "== $$pkg $$f"; go test -run='^$$' -fuzz="^$$f$$" -fuzztime=$${FUZZTIME:-10s} $$pkg || exit 1; \
	  done; \
	done

lint: ## go vet + gofmt check
	go vet ./...
	@out=$$(gofmt -l cmd internal examples integrations web/embed.go); \
	  if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

integrations: ## Validate integration manifests, build vendor packages (CONFIG=… or PUBLIC_URL=https://…)
	go test ./internal/integrations/ -run 'Manifest|Package|StableGUID'
	go run ./cmd/plenum-integrations $(if $(CONFIG),-config $(CONFIG)) $(if $(PUBLIC_URL),-public-url $(PUBLIC_URL)) -out $(BIN)/integrations

config-check: build ## Validate every sample configuration
	@for f in config/*.yaml; do printf '%-34s' $$f; $(BIN)/plenum config check -config $$f || exit 1; done

loadtest: build ## Load test a running server: make loadtest CODE=123456 N=2000
	$(BIN)/plenum-loadtest -url $${URL:-http://localhost:8080} -code $(CODE) -participants $${N:-1000}

screenshots: ## Regenerate the USAGE.md screenshots in docs/screenshots/usage (Playwright + Chromium)
	cd web && npm run screenshots

dev: ## Run Go server + Vite dev server (hot reload) — Linux and macOS
	scripts/dev.sh

run: build ## Run the built binary with config/dev.yaml
	@mkdir -p data
	$(BIN)/plenum serve -dev -config config/dev.yaml

docker: ## Build the container image
	docker build -f deploy/docker/Dockerfile --build-arg VERSION=$(VERSION) -t $(IMAGE) .

k8s: build ## Validate the Helm chart and Kubernetes manifests (needs helm, kubeconform, kustomize)
	PLENUM=$(BIN)/plenum scripts/k8s-validate.sh

seccomp-profile: ## Regenerate the Kubernetes seccomp profile from the systemd unit's filter
	python3 -I deploy/kubernetes/seccomp/generate.py

selinux: ## Build the SELinux policy module (deploy/selinux/plenum.pp)
	$(MAKE) -C deploy/selinux

clean: ## Remove build outputs (bin/, coverage files, SELinux build dir)
	go clean
	rm -f coverage.out coverage.html deploy/selinux/plenum.pp
	rm -f $(BIN)/plenum $(BIN)/plenum-loadtest

.PHONY: help web build all test test-race test-web cover fuzz lint integrations config-check loadtest screenshots dev run docker k8s seccomp-profile selinux clean
