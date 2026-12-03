package main

import (
	"os"

	"github.com/nNightBMO/ngit/internal/cli"
)

// version is injected at build time:
//
//	go build -ldflags "-X main.version=v0.1.0" ./cmd/ngit
var version = "dev"

func main() {
	if err := cli.Execute(version, os.Args[1:]); err != nil {
		os.Exit(1)
	}
}
