// Command server runs the Cobham Quiz HTTP/WebSocket backend and operational CLI subcommands.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "serve":
			fmt.Println("cobham-quiz backend scaffold ready")
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", os.Args[1])
			os.Exit(2)
		}
	}
	fmt.Println("cobham-quiz backend scaffold ready")
}
