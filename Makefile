VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo v1.0.10)
COMMIT ?= $(shell git rev-parse --short=7 HEAD 2>/dev/null || echo dev)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X panel/internal/version.Version=$(VERSION) -X panel/internal/version.Commit=$(COMMIT) -X panel/internal/version.BuildTime=$(BUILD_TIME)

.PHONY: all frontend lint test-frontend build build-linux build-agent-lite build-probe dev-server dev-frontend vet test test-race docker clean

all: frontend build

frontend:
	cd frontend && pnpm install --frozen-lockfile && pnpm run lint && pnpm test && pnpm run typecheck && pnpm build

lint:
	cd frontend && pnpm run lint
	go vet ./...

test-frontend:
	cd frontend && pnpm test

test-race:
	go test -race -count=1 ./...

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -ldflags="$(LDFLAGS)" -o bin/panel-server ./cmd/panel-server
	CGO_ENABLED=0 go build -ldflags="$(LDFLAGS)" -o bin/panel-agent ./cmd/panel-agent
	CGO_ENABLED=0 go build -ldflags="$(LDFLAGS)" -o bin/panelctl ./cmd/panelctl

build-linux: frontend
	mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o bin/panel-server-linux-amd64 ./cmd/panel-server
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o bin/panel-agent-linux-amd64 ./cmd/panel-agent
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o bin/panel-server-linux-arm64 ./cmd/panel-server
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o bin/panel-agent-linux-arm64 ./cmd/panel-agent

build-agent-lite:
	mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags agent_lite -ldflags="$(LDFLAGS)" -o bin/panel-agent-lite-linux-amd64 ./cmd/panel-agent
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -tags agent_lite -ldflags="$(LDFLAGS)" -o bin/panel-agent-lite-linux-arm64 ./cmd/panel-agent

build-probe:
	mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o bin/panel-probe-linux-amd64 ./cmd/panel-probe
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o bin/panel-probe-linux-arm64 ./cmd/panel-probe

dev-server:
	PANEL_ALLOW_HTTP=1 go run ./cmd/panel-server

dev-frontend:
	cd frontend && pnpm dev

vet:
	go vet ./...
	GOOS=linux GOARCH=amd64 go vet ./...

test:
	go test -count=1 ./...

docker:
	docker build -t panel-server:$(VERSION) --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) .

clean:
	rm -rf bin release
