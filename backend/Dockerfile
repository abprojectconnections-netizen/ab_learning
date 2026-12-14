# Multi-stage Dockerfile for AB Learning Go API
FROM golang:1.26-alpine AS builder

WORKDIR /src

RUN apk add --no-cache git build-base ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /app/ab-api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /app/ab-seed ./cmd/seed && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /app/ab-bootstrap-admin ./cmd/bootstrap-admin

FROM alpine:3.21

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /app/ab-api /usr/local/bin/ab-api
COPY --from=builder /app/ab-seed /usr/local/bin/ab-seed
COPY --from=builder /app/ab-bootstrap-admin /usr/local/bin/ab-bootstrap-admin
COPY --from=builder /src/db/migrations /app/db/migrations
COPY --from=builder /src/db/seed /app/db/seed

ENV PORT=8080
ENV MIGRATIONS_DIR=/app/db/migrations

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/ab-api"]