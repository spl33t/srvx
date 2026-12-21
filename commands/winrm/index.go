package winrmcmd

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/masterzen/winrm"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type actions struct {
	connect func(context.Context, *cli.IO, project.Config) (*winrm.Client, string, error)
	run     func(context.Context, io.Writer, *winrm.Client, string, io.ReadCloser, io.Writer) error
}

func Index(ctx context.Context, call cli.Invocation, args Args) error {
	return execute(ctx, call, args, actions{connect: Connect, run: Run})
}

func execute(ctx context.Context, call cli.Invocation, args Args, steps actions) error {
	a := call.Terminal
	script := args.Exec
	if script == "" {
		return errors.New("winrm требует --exec с командой")
	}
	if !call.Config.IsWindows() {
		return errors.New("WinRM требует Windows-сервер")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	client, _, err := steps.connect(ctx, a, call.Config)
	if err != nil {
		return err
	}
	command := powershell.Command(powershell.UTF8Input + script)
	return steps.run(ctx, a.Err, client, command, io.NopCloser(strings.NewReader("")), a.Out)
}
