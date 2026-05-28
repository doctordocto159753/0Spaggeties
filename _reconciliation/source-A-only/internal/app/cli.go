package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

func RunCLI(args []string, _ io.Writer, errOut io.Writer) int {
	fs := flag.NewFlagSet("relay", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var configPath string
	fs.StringVar(&configPath, "config", "config.yaml", "path to the Falafel configuration file")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(errOut, "flags: %v\n", err)
		return 2
	}
	r := New()
	if err := r.Start(configPath); err != nil {
		fmt.Fprintf(errOut, "%v\n", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	if err := r.Stop(); err != nil {
		fmt.Fprintf(errOut, "%v\n", err)
		return 1
	}
	return 0
}

func RunCLIFromOS() {
	os.Exit(RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}
