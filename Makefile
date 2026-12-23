.PHONY: build run worker test vet clean

build:
	go build -o bin/nexus-mail-server ./cmd/server
	go build -o bin/nexus-mail-worker ./cmd/worker

run:
	go run ./cmd/server

worker:
	go run ./cmd/worker

test:
	go test -race -v ./...

vet:
	go vet ./...

clean:
	rm -rf bin coverage.out
