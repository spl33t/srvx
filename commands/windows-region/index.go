package region

import (
	"bytes"
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	winrmcmd "github.com/spl33t/srvx/srvx-go/commands/winrm"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
)

//go:embed files
var scripts embed.FS

const regionPrefix = "files/"
const regionPrompt = "SRVX_GO_PROMPT:"

type regionBundle struct {
	Run, Profiles, Configure, Server string
	Arguments                        []string
}

func psSource(path string) (string, error) {
	data, err := scripts.ReadFile(path)
	return strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\uFEFF"), err
}

var helpLine = regexp.MustCompile(`(?m)^    Write-Host '([^']*)'$`)
var presetLine = regexp.MustCompile(`(?m)^\s*Code\s*= '([^']+)'\n\s*Label\s*= '([^']+)'`)

func Help(a *cli.IO) error {
	run, err := psSource(regionPrefix + "run.ps1")
	if err != nil {
		return err
	}
	profiles, err := psSource(regionPrefix + "profiles.ps1")
	if err != nil {
		return err
	}
	start, end := strings.Index(run, "function Show-Usage"), strings.Index(run, "function Parse-CliOptions")
	if start < 0 || end <= start {
		return errors.New("справка windows-region не найдена")
	}
	for _, line := range helpLine.FindAllStringSubmatch(run[start:end], -1) {
		fmt.Fprintln(a.Out, strings.ReplaceAll(line[1], "srvx ", "srvx "))
		if line[1] == "Доступные пресеты:" {
			for _, preset := range presetLine.FindAllStringSubmatch(profiles, -1) {
				fmt.Fprintf(a.Out, "  %-6s %s\n", preset[1], preset[2])
			}
		}
	}
	return nil
}

func buildRegionBundle(server string, args []string) (regionBundle, error) {
	bundle := regionBundle{Server: server, Arguments: append([]string{}, args...)}
	var err error
	bundle.Run, err = psSource(regionPrefix + "run.ps1")
	if err != nil {
		return bundle, err
	}
	bundle.Profiles, err = psSource(regionPrefix + "profiles.ps1")
	if err != nil {
		return bundle, err
	}
	bundle.Configure, err = psSource(regionPrefix + "remote/configure.ps1")
	if err != nil {
		return bundle, err
	}
	const oldPrompt = "$ans = Read-Host $Prompt"
	if !strings.Contains(bundle.Run, oldPrompt) {
		return bundle, errors.New("приглашение windows-region не найдено")
	}
	bundle.Run = strings.Replace(bundle.Run, oldPrompt, `[Console]::Out.WriteLine('SRVX_GO_PROMPT:'+[Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Prompt)))
    [Console]::Out.Flush()
    $ans = [Console]::In.ReadLine()
    if ($null -eq $ans) { throw 'Input closed' }`, 1)
	return bundle, nil
}

const regionBootstrap = powershell.UTF8Input + `
$bundle=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadLine())) | ConvertFrom-Json
$dir=Join-Path $env:TEMP ('srvx-region-'+[guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($dir) | Out-Null
try {
    $utf8bom=New-Object Text.UTF8Encoding($true)
    [IO.File]::WriteAllText((Join-Path $dir 'run.ps1'),$bundle.Run,$utf8bom)
    [IO.File]::WriteAllText((Join-Path $dir 'profiles.ps1'),$bundle.Profiles,$utf8bom)
    [IO.File]::WriteAllText((Join-Path $dir 'configure.ps1'),$bundle.Configure,$utf8bom)
    $global:LASTEXITCODE=0
    & (Join-Path $dir 'run.ps1') -Server $bundle.Server -CliArgs ([string[]]$bundle.Arguments)
    $ec=$LASTEXITCODE
} finally {
    Remove-Item -LiteralPath $dir -Recurse -Force -ErrorAction SilentlyContinue
}
exit $ec
`

type regionOutput struct {
	a       *cli.IO
	in      io.WriteCloser
	pending []byte
}

func (r *regionOutput) Write(data []byte) (int, error) {
	r.pending = append(r.pending, data...)
	for {
		i := bytes.IndexByte(r.pending, '\n')
		if i < 0 {
			break
		}
		line := r.pending[:i+1]
		r.pending = r.pending[i+1:]
		if message, ok := strings.CutPrefix(strings.TrimSpace(string(line)), regionPrompt); ok {
			label, err := base64.StdEncoding.DecodeString(message)
			if err != nil {
				return 0, err
			}
			answer, err := r.a.Prompt(strings.TrimSuffix(string(label), ":"), "")
			if err != nil {
				_ = r.in.Close()
				return 0, err
			}
			if _, err := io.WriteString(r.in, answer+"\n"); err != nil {
				return 0, err
			}
		} else if _, err := r.a.Out.Write(line); err != nil {
			return 0, err
		}
	}
	return len(data), nil
}

func runRegion(a *cli.IO, payload string, run func(*os.File, io.Writer) error) error {
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	defer writer.Close()
	go func() { _, _ = io.WriteString(writer, payload) }()
	out := &regionOutput{a: a, in: writer}
	err = run(reader, out)
	if len(out.pending) > 0 {
		_, _ = a.Out.Write(out.pending)
	}
	return err
}

func HelpRequested(args []string) bool {
	for _, arg := range args {
		normalized := strings.ToLower(strings.TrimLeft(arg, "-"))
		if normalized == "h" || normalized == "help" || normalized == "/?" {
			return true
		}
	}
	return false
}

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg, args := call.Terminal, call.Config, call.Args
	if !cfg.IsWindows() {
		return errors.New("windows-region применима только к Windows-серверу")
	}
	bundle, err := buildRegionBundle(cfg.Server, args)
	if err != nil {
		return err
	}
	data, err := json.Marshal(bundle)
	if err != nil {
		return err
	}
	payload := base64.StdEncoding.EncodeToString(data) + "\n"
	command := powershell.Command(regionBootstrap)
	fmt.Fprintln(a.Err, "[*] Проверяем доступность SSH для настройки региона Windows...")
	if cfg.User != "" && platform.TCPAvailable(ctx, cfg.Server, cfg.Port, 2500*time.Millisecond) {
		err = sshcmd.WithAuth(ctx, cfg, cfg.Passwords, func(auth sshcmd.Auth) error {
			return runRegion(a, payload, func(in *os.File, out io.Writer) error {
				return sshcmd.Run(ctx, a.Err, cfg, auth, command, in, out, "-T", "-o", "StrictHostKeyChecking=accept-new")
			})
		})
		var connectionError *sshcmd.ConnectError
		if !errors.As(err, &connectionError) || ctx.Err() != nil {
			return err
		}
		fmt.Fprintln(a.Err, "[!] Подключение SSH не удалось. Переходим к WinRM:", err)
	} else {
		fmt.Fprintln(a.Err, "[*] SSH недоступен или пользователь SSH не указан. Переходим к WinRM.")
	}
	client, _, err := winrmcmd.Connect(ctx, a, cfg)
	if err != nil {
		return fmt.Errorf("доступ к Windows через SSH или WinRM недоступен: %w", err)
	}
	return runRegion(a, payload, func(in *os.File, out io.Writer) error {
		return winrmcmd.Run(ctx, a.Err, client, command, in, out)
	})
}
