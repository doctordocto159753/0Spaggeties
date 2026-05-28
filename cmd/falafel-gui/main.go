package main

import (
	"fmt"
	"os"

	"falafel/internal/gui"
)

func main() {
	fmt.Fprintf(os.Stdout, "0Spaggeties GUI legacy launcher. Use cmd/0spaggeties-gui. default_config=%s\n", gui.DefaultConfigPath())
}
