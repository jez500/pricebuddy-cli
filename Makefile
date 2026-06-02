.PHONY: build build-mcp build-all test lint install install-mcp clean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/jez500/price-buddy-cli/internal/cli.version=$(VERSION)

build:
	go build -ldflags "$(LDFLAGS)" -o bin/pricebuddy ./cmd/pricebuddy

build-mcp:
	go build -ldflags "-s -w" -o bin/pricebuddy-mcp ./cmd/pricebuddy-mcp

build-all: build build-mcp

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/pricebuddy

install-mcp:
	go install ./cmd/pricebuddy-mcp

clean:
	rm -rf bin/
