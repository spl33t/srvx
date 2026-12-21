package installopenssh

import (
	"context"

	"github.com/spl33t/srvx/srvx-go/commands/setup-windows-access"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Index(ctx context.Context, call cli.Invocation) error {
	return setupwindowsaccess.InstallOpenSSH(ctx, call.Terminal, call.Config)
}
