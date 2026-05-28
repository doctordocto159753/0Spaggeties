package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"falafel/internal/telebridge"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	if code != 0 {
		os.Exit(code)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("telebridge-node", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var configPath string
	var role string
	fs.StringVar(&configPath, "config", "deploy/telebridge/config.relay.example.yaml", "path to 0Spaggeties TeleBridge config")
	fs.StringVar(&role, "role", "", "optional role override: client, relay, hybrid")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, secret, err := telebridge.LoadConfig(configPath)
	if err != nil {
		fmt.Fprintf(stderr, "telebridge config: %v\n", err)
		return 2
	}
	if role != "" {
		switch role {
		case "client", "relay", "hybrid":
		default:
			fmt.Fprintf(stderr, "telebridge role: unsupported value %q\n", role)
			return 2
		}
		cfg.Role = role
	}
	svc, err := telebridge.NewService(cfg, secret)
	if err != nil {
		fmt.Fprintf(stderr, "telebridge init: %v\n", err)
		return 2
	}
	emitStartupStatus(stdout, cfg)
	if err := svc.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(stderr, "telebridge run: %v\n", err)
		return 1
	}
	return 0
}

func emitStartupStatus(out io.Writer, cfg telebridge.TeleBridgeConfig) {
	if out == nil {
		return
	}
	role := strings.TrimSpace(cfg.Role)
	if role == "client" || role == "hybrid" {
		enabled := cfg.Client.SOCKS5.Enabled == nil || *cfg.Client.SOCKS5.Enabled
		if enabled {
			addr := net.JoinHostPort(cfg.Client.SOCKS5.Host, strconv.Itoa(cfg.Client.SOCKS5.Port))
			fmt.Fprintf(out, "0Spaggeties telebridge %s role: local SOCKS5 listener %s\n", role, addr)
		}
	}
	if role == "relay" || role == "hybrid" {
		listen := strings.TrimSpace(cfg.Server.Listen)
		if listen != "" {
			fmt.Fprintf(out, "0Spaggeties telebridge %s role: relay listener %s\n", role, listen)
		}
	}
}
