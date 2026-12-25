# make         the server with the web app inside, in bin/flint
# make test    everything that is checked before a release
# make demo    the static demo, in web/dist-demo (CLIENT=configs/<name> for another client)
CLIENT ?= configs/kho
GO := go
GOROOT := $(shell $(GO) env GOROOT)

.PHONY: all web build test types wasm demo clean
all: web build

web/node_modules: web/package-lock.json
	cd web && npm ci --no-fund --no-audit
	touch $@

types:
	$(GO) run ./cmd/gentypes

wasm:
	GOOS=js GOARCH=wasm $(GO) build -trimpath -ldflags="-s -w" -o web/src/demo/flint.wasm ./cmd/demo
	cp $(GOROOT)/lib/wasm/wasm_exec.js web/src/demo/wasm_exec.js

web: web/node_modules types
	cd web && npm run build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o bin/flint ./cmd/flint

demo: web/node_modules types wasm
	cd web && npm run build:demo
	$(GO) run ./cmd/demosite $(DEMOFLAGS) $(CLIENT) web/dist-demo

test: web/node_modules
	$(GO) vet ./...
	GOOS=js GOARCH=wasm $(GO) vet ./cmd/demo ./internal/platform/database
	$(GO) test ./...
	cd web && npm run check

clean:
	rm -rf bin web/dist/assets web/dist-demo web/src/demo/flint.wasm web/src/demo/wasm_exec.js
