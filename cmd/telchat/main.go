// Command telchat is a terminal chat client.
package main

import (
	"os"

	"github.com/Erasmo-Veloso/telchat/internal/client/cli"
)

func main() {
	os.Exit(cli.Main())
}
