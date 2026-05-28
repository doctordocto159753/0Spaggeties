package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	cdnfinalizer "falafel/server/cdn_finalizer"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "config.example.yaml", "path to finalizer config")
	flag.Parse()

	cfg, secret, err := cdnfinalizer.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	server, err := cdnfinalizer.NewServer(cfg, secret)
	if err != nil {
		log.Fatalf("init: %v", err)
	}
	httpServer := &http.Server{
		Addr:    cfg.Server.Listen,
		Handler: server.Handler(),
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}
