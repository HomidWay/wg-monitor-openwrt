package main

import (
	"fmt"
	"wg-monitor/internal/interfaces/cli"
)

func main() {
	runner := cli.NewRunner()

	if err := runner.Run(); err != nil {
		fmt.Printf("Error running application: %v\n", err)
	}
}
