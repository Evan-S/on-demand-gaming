package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"on-demand-gaming/bot/internal/bot"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := bot.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
