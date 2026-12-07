package main

import (
	"errors"
	"fmt"
	"os"

	"kubeprobes/internal/cli"
	"kubeprobes/internal/scanner"
)

func main() {
	if err := cli.Execute(); err != nil {
		// Probe findings are already reported by the scanner; just exit non-zero.
		var issues *scanner.ProbeIssuesFoundError
		if !errors.As(err, &issues) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		os.Exit(1)
	}
}
