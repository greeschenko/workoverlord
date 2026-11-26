.PHONY: run build test vet client-install client-dev client-build client-test test-all docker docker-run clean

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./... -count=1

vet:
	go vet ./...

client-install:
	cd client && npm install

client-dev:
	cd client && npm run dev

client-build:
	cd client && npm run build

client-test:
	cd client && npm test

# Full gate: Go backend + client (npm install once first).
test-all: test client-test

docker:
	docker build -t workoverlord:latest .

docker-run:
	docker run --rm -p 8080:8080 -v workoverlord-data:/app/data workoverlord:latest

clean:
	rm -rf bin client/dist
