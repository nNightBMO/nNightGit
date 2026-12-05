# nNightGit — build automation.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  = -s -w -X main.version=$(VERSION)
BIN      = bin/ngit

.PHONY: build install test vet fmt clean release

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/ngit

install:
	go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/ngit

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -rf bin dist

# Cross-compile single static binaries for common platforms.
release: clean
	mkdir -p dist
	GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ngit-linux-amd64   ./cmd/ngit
	GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ngit-linux-arm64   ./cmd/ngit
	GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ngit-darwin-amd64  ./cmd/ngit
	GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ngit-darwin-arm64  ./cmd/ngit
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ngit-windows-amd64.exe ./cmd/ngit
	GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ngit-windows-arm64.exe ./cmd/ngit
