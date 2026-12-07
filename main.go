package main

import (
	"os"

	"github.com/eureka-corp/aidx-cli/cmd"
)

func main() {
	if cmd.Execute() != nil {
		os.Exit(1)
	}
}
