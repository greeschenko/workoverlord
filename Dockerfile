# syntax=docker/dockerfile:1
# Build stage 1: compile the SPA.
FROM node:22-alpine AS client
WORKDIR /client
COPY client/package.json client/package-lock.json ./
RUN npm ci
COPY client/ ./
RUN npm run build

# Build stage 2: embed the SPA and compile the single static binary.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=client /client/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/workoverlord ./cmd/api

# Runtime stage: minimal, non-root, data on a volume; no browser in containers.
FROM alpine:3.20
RUN adduser -D -u 10001 app
USER app
WORKDIR /app
COPY --from=build /out/workoverlord /app/workoverlord
EXPOSE 8080
ENV ADDR=0.0.0.0:8080 \
    DB_PATH=/app/data/workoverlord.db \
    BLOB_DIR=/app/data/blobs
VOLUME /app/data
ENTRYPOINT ["/app/workoverlord", "--no-open"]
