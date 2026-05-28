package main

import (
	"falafel/internal/app"
	"os"
)

func main() {
	os.Exit(app.RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}
