.PHONY: run build test vet client-install client-dev client-build client-test acceptance screenshots test-all docker docker-run clean

# Release/tag version stamped into the binary; plain builds fall back to dev.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS ?= -X main.version=$(VERSION)

# The binary embeds the compiled SPA, so the client is built first.
run: build
	./bin/workoverlord $(ARGS)

build: client-build
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/workoverlord ./cmd/api

test:
	go test ./... -count=1

vet:
	go vet ./...

client-install:
	cd client && npm install

client-dev:
	cd client && npm run dev

client-build:
	@test -d client/node_modules || (cd client && npm ci)
	cd client && npm run build
	rm -rf internal/web/dist
	mkdir -p internal/web/dist
	cp -r client/dist/. internal/web/dist/
	touch internal/web/dist/.keep

client-test:
	cd client && npm test

# End-to-end acceptance against the compiled binary (Playwright + Chromium).
acceptance: build
	cd client && npx playwright test

# Regenerate README screenshots + the animated tour from a throwaway demo DB.
screenshots: build
	cd client && npx playwright test -c screenshots/playwright.config.ts
	cd client && node screenshots/make-demo-gif.mjs

# Full gate: Go backend + client units (npm install once first).
test-all: test client-test

docker:
	docker build -t workoverlord:latest .

docker-run:
	docker run --rm -p 8080:8080 -v workoverlord-data:/app/data workoverlord:latest

clean:
	rm -rf bin client/dist client/test-results client/playwright-report
	rm -rf internal/web/dist
	mkdir -p internal/web/dist
	touch internal/web/dist/.keep
