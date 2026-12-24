// Package main is the entry point of bp, the BusyPeople command line app.
package main

import (
	"context"
	"os"
	"os/signal"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := app.Run(ctx, app.OS(), os.Args, commands.All()...)
	stop()
	os.Exit(code)
}
