package cmd

import (
	"github.com/alexfalkowski/go-service/v3/cli"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// RegisterServer adds the server command with its configuration flag.
func RegisterServer(command cli.Commander) {
	cmd := command.AddServer("server", "Start einblick server", Module)
	cmd.AddConfig(strings.Empty)
}
