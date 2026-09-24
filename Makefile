.PHONY: run build test vet docker docker-run clean

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./... -count=1

vet:
	go vet ./...

docker:
	docker build -t workoverlord:latest .

docker-run:
	docker run --rm -p 8080:8080 -v workoverlord-data:/app/data workoverlord:latest

clean:
	rm -rf bin