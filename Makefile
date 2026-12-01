BINARY := build/narthex
VERSION ?= $(shell (git describe --tags --abbrev=0 2>/dev/null || echo v0.0.1) | sed 's/^v//')
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build run setup passwd smoke tidy clean client client-test client-run

build:
	mkdir -p build
	go build -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/narthex

run:
	go run ./cmd/narthex serve

setup:
	go run ./cmd/narthex setup

passwd:
	go run ./cmd/narthex passwd

smoke:
	./scripts/smoke-test.sh

tidy:
	go mod tidy
	cd client && go mod tidy

# Wails v3 client (desktop + mobile). The client is a separate Go module so
# the server binary keeps its minimal dependency set.
WAILS3 ?= $(shell go env GOPATH)/bin/wails3

client:
	cd client && $(WAILS3) build

client-test:
	cd client && go test ./...

client-run:
	cd client && $(WAILS3) task run

clean:
	rm -rf build client/bin client/client client/.task