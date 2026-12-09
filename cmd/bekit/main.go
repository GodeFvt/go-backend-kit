package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/GodeFvt/go-backend-kit/internal/kit"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := kit.Run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "bekit:", err)
		os.Exit(1)
	}
}
