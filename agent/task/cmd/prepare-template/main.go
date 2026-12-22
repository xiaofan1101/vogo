// Command prepare-template writes the only two public inputs to gf pack.
package main

import (
	"fmt"
	"os"

	clientconfig "vogo-agent-client/config"
	"vogo-task-agent/internal/config"
)

func main() {
	if err := clientconfig.StageTemplate(os.Args[1:], config.PrepareTemplate); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
