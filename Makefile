SHELL := /bin/bash
.PHONY: setup generate format fast audit fuzz check verify smoke build dev demo clean prune

setup:
	npm ci --no-fund --no-audit
	npm --prefix codegen ci --no-fund --no-audit
	scripts/download-go
	scripts/sqlc version

generate:
	scripts/sqlc generate
	npm run generate

format:
	gofmt -w cmd internal
	npm run format

fast:
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; exit 1; }
	scripts/sqlc diff
	npm --prefix codegen run generate -- --check
	npm run format:check
	npm run check
	go vet ./...
	go test -short ./...

audit:
	go mod verify
	go mod tidy -diff
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
	npm audit --audit-level=high
	npm --prefix codegen audit --audit-level=high

fuzz:
	go test ./internal/core -run "^$$" -fuzz "^FuzzFold$$" -fuzztime=10s -parallel=2
	go test ./internal/core -run "^$$" -fuzz "^FuzzKeywords$$" -fuzztime=10s -parallel=2

check: fast audit
	$(MAKE) build
	go test -race -shuffle=on -count=1 ./...
	$(MAKE) fuzz

verify: check
	npm test -- --reporter=list

SMOKE_IMAGE ?= jobs-smoke:test
smoke:
	docker build --build-arg GIT_SHA=$$(git rev-parse --verify HEAD 2>/dev/null || echo local) -t "$(SMOKE_IMAGE)" .
	tests/container.sh "$(SMOKE_IMAGE)"

build:
	npm run build
	scripts/server-notices > dist/server-notices.txt
	cp LICENSE dist/LICENSE.txt

demo: build
	scripts/demo

dev: build
	npm start

REMOVE := $(if $(filter 1,$(DRY_RUN)),echo) rm -rf --
clean:
	$(REMOVE) dist coverage
prune: clean
	$(REMOVE) .tools/sqlc .tools/sqlc.tar.gz node_modules codegen/node_modules
