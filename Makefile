VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS  = -s -w \
  -X github.com/usxs/mote/internal/version.Version=$(VERSION) \
  -X github.com/usxs/mote/internal/version.Commit=$(COMMIT) \
  -X github.com/usxs/mote/internal/version.BuildDate=$(DATE)
IMAGE   ?= ghcr.io/usxs/mote
BASE    ?= http://127.0.0.1:8787

.PHONY: help build run test vet fmt snapshot docker docker-run clean pages deploy-backend deploy-pages publish

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  %-12s %s\n", $$1, $$2}'

build: ## Build the server into ./bin/mote
	@mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/mote ./cmd/mote

run: ## Run locally with ./data as the data directory
	go run ./cmd/mote

test: ## Run the test suite
	go test ./...

vet: ## Run go vet
	go vet ./...

fmt: ## Format Go sources
	gofmt -w $$(find . -name '*.go' -not -path './.git/*')

snapshot: ## Export frontend/snapshot.json from a running instance
	go run ./tools/snapshot -base $(BASE) -out frontend/snapshot.json

pages: ## Build the Cloudflare Pages upload directory into dist/pages
	bash ./scripts/pages-build.sh

deploy-backend: ## Pull the current commit image and recreate the Docker container
	bash ./scripts/deploy-backend.sh

deploy-pages: ## Build and deploy the frontend to Cloudflare Pages
	bash ./scripts/deploy-pages.sh

publish: ## Test, push, deploy backend, refresh snapshot, deploy Pages
	bash ./scripts/publish.sh "$(MSG)"

docker: ## Build the Docker image
	docker build \
	  --build-arg VERSION=$(VERSION) \
	  --build-arg COMMIT=$(COMMIT) \
	  --build-arg BUILD_DATE=$(DATE) \
	  -t $(IMAGE):$(VERSION) -t $(IMAGE):latest .

docker-run: ## Run the image with a named volume
	docker run --rm -p 8787:8787 -v mote-data:/data $(IMAGE):latest

clean: ## Remove build artifacts
	rm -rf bin dist coverage.out
