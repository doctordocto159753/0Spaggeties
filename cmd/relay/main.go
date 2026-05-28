package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"falafel/internal/app"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "config.yaml", "path to the 0Spaggeties configuration file")
	flag.Parse()

	runtime := app.NewRuntime(app.Options{})
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := runtime.Run(ctx, configPath); err != nil {
		fmt.Fprintf(os.Stderr, "0Spaggeties runtime error: %v\n", err)
		os.Exit(1)
	}
}
