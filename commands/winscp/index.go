package winscp

import (
	"context"

	"github.com/spl33t/srvx/srvx-go/commands/sftp"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

// The command catalog restricts this alias to Windows.
func Index(ctx context.Context, call cli.Invocation) error {
	return sftp.Index(ctx, call)
}
