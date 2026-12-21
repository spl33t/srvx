package testutil

import (
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

// Options uses the command's real syntax when testing an action without the dispatcher.
func Options[T any](t testing.TB, command cli.Definition[T], args ...string) T {
	t.Helper()
	opts, err := command.Parse(args)
	if err != nil {
		t.Fatal(err)
	}
	return opts
}
