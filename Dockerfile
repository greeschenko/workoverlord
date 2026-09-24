# Build stage: pure-Go SQLite driver means CGO_ENABLED=0 static binary.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Runtime stage: minimal, non-root, data on a volume so it works identically
# as a local process or in Docker.
FROM alpine:3.20
RUN adduser -D -u 10001 app
USER app
WORKDIR /app
COPY --from=build /out/api /app/api
EXPOSE 8080
ENV ADDR=:8080 \
    DB_PATH=/app/data/workoverlord.db \
    BLOB_DIR=/app/data/blobs
VOLUME /app/data
ENTRYPOINT ["/app/api"]