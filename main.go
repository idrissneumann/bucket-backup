// bucket-backup sends a file to object storage buckets, and removes the
// expired backups. It's a batch: it runs once, then exits.
package main

import (
	"context"
	_ "embed"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"bucket-backup/internal/cli"
)

//go:embed VERSION
var version string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Execute(ctx, strings.TrimSpace(version), os.Args[1:])
	stop()
	os.Exit(code)
}
