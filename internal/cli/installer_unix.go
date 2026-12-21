//go:build linux || darwin

package cli

import "context"

func (*IO) installer(context.Context, string) func() error { return nil }
