# Multi-stage Dockerfile for QFlow Go Backend (api, migrate, seeder)
FROM golang:1.26-alpine AS builder

WORKDIR /src
RUN apk add --no-cache git ca-certificates

COPY backend/go.mod backend/go.sum ./backend/
WORKDIR /src/backend
RUN go mod download

COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/seeder ./cmd/seeder

FROM alpine:3.21

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata wget

COPY --from=builder /out/api /app/api
COPY --from=builder /out/migrate /app/migrate
COPY --from=builder /out/seeder /app/seeder
COPY backend/migrations /app/migrations
COPY docs/openapi.yaml /app/docs/openapi.yaml

EXPOSE 8080
CMD ["/app/api"]
