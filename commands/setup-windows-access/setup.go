package setupwindowsaccess

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"io"
	"strings"

	winrmcmd "github.com/spl33t/srvx/srvx-go/commands/winrm"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

//go:embed files/setup.ps1
var setupScript []byte

func SetupWinRM(ctx context.Context, a *cli.IO, cfg project.Config, mode string) (string, error) {
	client, login, err := winrmcmd.Connect(ctx, a, cfg)
	if err != nil {
		return "", err
	}
	ps := powershell.UTF8Input + `$script=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadLine()));` +
		`$file=Join-Path $env:TEMP ('srvx-setup-'+[guid]::NewGuid().ToString('N')+'.ps1');` +
		`try { [IO.File]::WriteAllText($file,$script,(New-Object Text.UTF8Encoding($true))); $global:LASTEXITCODE=0; & $file -Mode ` +
		powershell.Quote(mode) + ` -RequireElevated; $ec=$LASTEXITCODE } finally { Remove-Item -LiteralPath $file -Force -ErrorAction SilentlyContinue }; exit $ec`
	payload := base64.StdEncoding.EncodeToString([]byte(strings.TrimPrefix(string(setupScript), "\uFEFF"))) + "\n"
	err = winrmcmd.Run(ctx, a.Err, client, powershell.Command(ps), io.NopCloser(strings.NewReader(payload)), a.Out)
	return login, err
}

func SaveUser(cfg project.Config, login string) error {
	if i := strings.LastIndex(login, "\\"); i >= 0 {
		login = login[i+1:]
	}
	if user, _, ok := strings.Cut(login, "@"); ok {
		login = user
	}
	return project.WithLock(cfg.Dir, func() error {
		current, err := project.Read(cfg.Dir)
		if err != nil {
			return err
		}
		if current.Server != cfg.Server {
			return errors.New("SERVER изменён во время настройки")
		}
		return project.WriteUser(current, login)
	})
}
