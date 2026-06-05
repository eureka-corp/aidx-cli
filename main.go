package main

import (
	"os"

	"github.com/xgarcia/aidx-cli/cmd"
)

func main() {
	if cmd.Execute() != nil {
		os.Exit(1)
	}
}
