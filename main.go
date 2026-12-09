// Command publicio publishes posts to the social networks an account is connected to, now or at
// a time set ahead.
package main

import (
	"os"
	"time"

	"publicio/internal/cli"
)

func main() {
	// Everything stored and logged is UTC.
	time.Local = time.UTC
	os.Exit(cli.Execute(os.Args[1:]))
}
