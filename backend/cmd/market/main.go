package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"amg-ecommerce/backend/cmd/market/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	args := os.Args[1:]
	if len(args) > 1 || (len(args) == 1 && args[0] != "seed-admin") {
		log.Fatal("usage: market [seed-admin]")
	}
	if err := app.Run(ctx, len(args) == 1); err != nil {
		log.Fatal(err)
	}
}
