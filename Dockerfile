# Multi-stage build for nexus-mail Go microservice
FROM golang:1.24-alpine AS builder
WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/nexus-mail-server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/nexus-mail-worker ./cmd/worker

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=builder /out/nexus-mail-server /usr/local/bin/nexus-mail-server
COPY --from=builder /out/nexus-mail-worker /usr/local/bin/nexus-mail-worker
COPY data/my_notes.txt /app/data/my_notes.txt

EXPOSE 8090
ENTRYPOINT ["nexus-mail-server"]
