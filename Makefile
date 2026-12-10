MAIN_PACKAGE_PATH := ./src/cmd
BINARY_NAME := DevPal.exe
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0")
COMMIT_SHA ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
# Comma-separated module path globs to treat as private (sets GOPRIVATE, which
# skips the public proxy and checksum DB). Override: make update-deps PRIVATE_REPOS=host/org/*
PRIVATE_REPOS ?= github.com/DaeMon87/*
STATICCHECK_VERSION ?= latest
GOVULNCHECK_VERSION ?= latest
LDFLAGS := -X 'main.Version=$(VERSION)' -X 'main.CommitSHA=$(COMMIT_SHA)'

.PHONY: help
help: # Show this message
	@grep -E '^[a-zA-Z_-]+:.*?# .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?# "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

.PHONY: frontend-install
frontend-install: # Install frontend dependencies
	npm ci

.PHONY: frontend
frontend: # Build the frontend assets
	npm run dev

.PHONY: build
build: # Build the Go binary (Docker/release config path)
	mkdir -p output
	go build -ldflags="$(LDFLAGS)" -o=./output/$(BINARY_NAME) $(MAIN_PACKAGE_PATH)

.PHONY: local-build
local-build: frontend # Build for local use (tag run_as_local -> config/local)
	mkdir -p output
	go build -tags run_as_local -ldflags="$(LDFLAGS)" -o=./output/$(BINARY_NAME) $(MAIN_PACKAGE_PATH)

.PHONY: local-run
local-run: local-build # Build and run locally
	./output/$(BINARY_NAME)

.PHONY: test
test: # Run Go tests
	go test ./...

.PHONY: update-deps
update-deps: # Update all Go deps incl. test deps (set PRIVATE_REPOS=host/org/* for private modules)
	GOPRIVATE="$(if $(PRIVATE_REPOS),$(PRIVATE_REPOS),$(shell go env GOPRIVATE))" go get -u -t -v all
	go mod tidy
	go mod verify

.PHONY: audit
audit: audit-go audit-frontend # Run all audits (Go and frontend)

.PHONY: audit-go
audit-go: # Go audit: fmt, tidy, verify, build, vet, staticcheck, govulncheck, race tests
	@test -z "$$(gofmt -l src)" || { echo "gofmt needed on:"; gofmt -l src; exit 1; }
	go mod tidy -diff
	go mod verify
	go build ./...
	go build -tags run_as_local ./...
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) -checks=all,-ST1000,-U1000 ./...
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...
	go test -race -vet=off ./...

.PHONY: audit-frontend
audit-frontend: # Frontend audit: npm lockfile vulnerabilities (production deps)
	npm audit --omit=dev

.PHONY: docker-build
docker-build: # Build the Docker image
	docker compose build

.PHONY: docker-run
docker-run: # Run via Docker on http://localhost:9010
	docker compose up
