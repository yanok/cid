.PHONY: all proto test build clean

all: proto build

proto:
	buf generate

test:
	go test -v ./...

build:
	go build -o bin/api-service ./cmd/api-service

clean:
	rm -rf bin/ pkg/api/v1/*.pb.go

fmt:
	go fmt ./...

lint:
	golangci-lint run

tidy:
	go mod tidy
