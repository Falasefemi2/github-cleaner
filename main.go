package main

import (
	"fmt"
	"os"

	"github.com/Falasefemi2/github-cleaner/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
