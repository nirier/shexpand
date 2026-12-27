package main

import (
	"context"
	"os"
	"os/signal"

	"shexpand/internal/cli"
	"shexpand/internal/output"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	cmd := cli.New()
	cmd.SetErr(output.Terminal(os.Stderr))
	if err := cmd.ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}
