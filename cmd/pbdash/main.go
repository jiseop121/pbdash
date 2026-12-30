package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/jiseop121/pbdash/internal/app"
)

func main() {
	// Let the JSON writer report EPIPE on stderr and stop the script before
	// running another command. Keep normal shell behavior for text output.
	if len(os.Args) > 1 && (os.Args[1] == "--json" || os.Args[1] == "--jsonl") {
		signal.Ignore(syscall.SIGPIPE)
	}
	code := app.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	os.Exit(code)
}
