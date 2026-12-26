// Package main provides the conba CLI entrypoint.
package main

import (
	"fmt"
	"os"

	"github.com/lazybytez/conba/internal/cli"
	"github.com/lazybytez/conba/internal/support/redact"
)

func main() {
	err := cli.Execute()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", redact.Credentials(err.Error()))
		os.Exit(1)
	}
}
