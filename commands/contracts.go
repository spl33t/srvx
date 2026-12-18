// Package commands contains the embedded contracts for srvx commands.
package commands

import "embed"

//go:embed */command.json
var Contracts embed.FS
