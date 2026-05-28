package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"falafel/internal/app"
	"falafel/internal/gui"
)

func main() {
	var addr string
	var configPath string
	var openBrowser bool
	flag.StringVar(&addr, "addr", "127.0.0.1:0", "localhost GUI listen address")
	flag.StringVar(&configPath, "config", gui.DefaultConfigPath(), "path to 0Spaggeties config file")
	flag.BoolVar(&openBrowser, "open", true, "open browser")
	flag.Parse()

	runtimeController := app.NewRuntime(app.Options{})
	controller := gui.NewController(runtimeController)
	web, err := gui.NewWebServer(gui.WebServerOptions{Controller: controller, ConfigPath: configPath})
	if err != nil {
		fmt.Fprintf(os.Stderr, "0Spaggeties GUI error: %v\n", err)
		os.Exit(1)
	}
	srv, ln, err := web.ListenAndServe(addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "0Spaggeties GUI listen error: %v\n", err)
		os.Exit(1)
	}
	url := "http://" + ln.Addr().String() + "/"
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok && tcp.IP.IsUnspecified() {
		url = fmt.Sprintf("http://127.0.0.1:%d/", tcp.Port)
	}
	fmt.Fprintf(os.Stdout, "0Spaggeties GUI ready: %s default_config=%s\n", url, configPath)
	if openBrowser {
		_ = openURL(url)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	_ = srv.Shutdown(context.Background())
	_ = runtimeController.Stop()
}

func openURL(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
