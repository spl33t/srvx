package region

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	winrmcmd "github.com/spl33t/srvx/srvx-go/commands/winrm"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
)

//go:embed files/remote/inspect.ps1
var inspectScript string

//go:embed files/remote/configure.ps1
var configureScript string

// Scripts and data travel on separate stdin lines. The command contains no user input.
const regionBootstrap = powershell.UTF8Input + `
$source=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadLine()))
$params=[Console]::In.ReadLine()
$file=Join-Path $env:TEMP ('srvx-region-'+[guid]::NewGuid().ToString('N')+'.ps1')
try {
    [IO.File]::WriteAllText($file,$source,(New-Object Text.UTF8Encoding($true)))
    & $file -ParamsBase64 $params
} finally {
    Remove-Item -LiteralPath $file -Force -ErrorAction SilentlyContinue
}
`

type remote func(source string, params any, out io.Writer) error

func executor(run func(string, io.ReadCloser, io.Writer) error) remote {
	return func(source string, params any, out io.Writer) error {
		data, err := json.Marshal(params)
		if err != nil {
			return err
		}
		script := []byte(strings.TrimPrefix(source, "\uFEFF"))
		body := base64.StdEncoding.EncodeToString(script) + "\n" + base64.StdEncoding.EncodeToString(data) + "\n"
		return run(powershell.Command(regionBootstrap), io.NopCloser(strings.NewReader(body)), out)
	}
}

func withRemote(ctx context.Context, call cli.Invocation, run func(remote) error) error {
	a, cfg := call.Terminal, call.Config
	fmt.Fprintln(a.Err, "[*] Проверяем доступность SSH для настройки региона Windows...")
	if cfg.User != "" && platform.TCPAvailable(ctx, cfg.Server, cfg.SSHPort(), 2500*time.Millisecond) {
		connected := false
		err := sshcmd.WithAuth(ctx, cfg, cfg.Passwords, func(auth sshcmd.Auth) error {
			connected = true
			return run(executor(func(command string, in io.ReadCloser, out io.Writer) error {
				defer in.Close()
				return sshcmd.Run(ctx, a.Err, cfg, auth, command, in, out)
			}))
		})
		// Once connected, never retry a partially executed plan over WinRM.
		var connectionError *sshcmd.ConnectError
		if connected || !errors.As(err, &connectionError) || ctx.Err() != nil {
			return err
		}
		fmt.Fprintln(a.Err, "[!] Подключение SSH не удалось. Переходим к WinRM.", err)
	} else {
		fmt.Fprintln(a.Err, "[*] SSH недоступен или пользователь SSH не указан. Переходим к WinRM.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	client, _, err := winrmcmd.Connect(ctx, a, cfg)
	if err != nil {
		return fmt.Errorf("доступ к Windows через SSH или WinRM недоступен: %w", err)
	}
	return run(executor(func(command string, in io.ReadCloser, out io.Writer) error {
		return winrmcmd.Run(ctx, a.Err, client, command, in, out)
	}))
}

func inspect(run remote, geo bool) (systemInfo, error) {
	var out bytes.Buffer
	var info systemInfo
	if err := run(inspectScript, struct{ Geo bool }{geo}, &out); err != nil {
		return info, fmt.Errorf("получить данные Windows: %w", err)
	}
	for line := range strings.SplitSeq(out.String(), "\n") {
		if data, ok := strings.CutPrefix(strings.TrimSpace(line), "SRVX_REGION_INFO="); ok {
			decoded, err := base64.StdEncoding.DecodeString(data)
			if err != nil || json.Unmarshal(decoded, &info) != nil {
				return info, errors.New("повреждён ответ Windows со списком локалей")
			}
			if geo {
				info.Geo = chooseGeo(info.Observations)
				if info.Geo == nil {
					return info, errors.New("не удалось определить GeoIP на сервере")
				}
			}
			return info, nil
		}
	}
	return info, errors.New("Windows не вернула сведения о локалях и часовых поясах")
}
