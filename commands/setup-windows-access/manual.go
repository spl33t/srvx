package setupwindowsaccess

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	smb2 "github.com/hirochachacha/go-smb2"
	"github.com/spl33t/srvx/srvx-go/commands/rdp"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

func PrepareRDP(ctx context.Context, a *cli.IO, cfg project.Config, mode, address string) error {
	dir, err := os.MkdirTemp("", "srvx-windows-setup-")
	if err != nil {
		return err
	}
	target, token := PrepareReport(ctx, cfg, a.Err)
	stamp := platform.RandomID()[:10]
	base := "srvx-install-openssh-" + stamp
	if mode == "Full" {
		base = "setup_windows_access-" + stamp
	}
	scriptName := base + ".ps1"
	script, err := platform.WriteTemp(dir, scriptName, setupScript)
	if err != nil {
		return err
	}
	text := "Скопируйте файлы в одну папку Windows и запустите " + base + ".cmd.\n" +
		"Подтвердите UAC и дождитесь сообщения OpenSSH Server: Running.\n" +
		"Если потребуется перезагрузка, перезагрузите компьютер и запустите файл ещё раз.\n" +
		"После установки вернитесь к srvx ssh. Если Taildrop не передал имя, укажите user в srvx.toml.\n"
	launcher := "@echo off\nsetlocal DisableDelayedExpansion\n" +
		"set \"SRVX_SETUP_SCRIPT=%~dp0" + scriptName + "\"\n" +
		"set \"SRVX_REPORT_TARGET=" + target + "\"\n" +
		"set \"SRVX_REPORT_ID=" + token + "\"\n" +
		`powershell.exe -NoProfile -Command "$q=[char]34; $a='-NoExit -NoProfile -ExecutionPolicy Bypass -File '+$q+$env:SRVX_SETUP_SCRIPT+$q+' -Mode ` +
		mode + ` -RequireElevated -LoginUser '+$q+$env:USERNAME+$q; if ($env:SRVX_REPORT_TARGET -and $env:SRVX_REPORT_ID) { $a+=' -ReportTarget '+$env:SRVX_REPORT_TARGET+' -ReportId '+$env:SRVX_REPORT_ID }; Start-Process powershell.exe -Verb RunAs -ArgumentList $a"` + "\nif errorlevel 1 pause\n"
	cmd, err := platform.WriteTemp(dir, base+".cmd", []byte(platform.CRLF(launcher)))
	if err != nil {
		return err
	}
	files := []string{script, cmd}
	if mode == "OpenSSHOnly" {
		guide, err := platform.WriteTemp(dir, "srvx-open-me-"+stamp+".txt", []byte("\uFEFF"+platform.CRLF(text)))
		if err != nil {
			return err
		}
		files = append(files, guide)
	}
	kit := ""
	switch {
	case mode == "OpenSSHOnly" && cfg.Tailscale && copySetupSMB(ctx, cfg, address, files) == nil:
		fmt.Fprintln(a.Out, "Файлы на общем рабочем столе Windows. Запустите", base+".cmd")
	case cfg.Tailscale && tailscale.Send(ctx, address, files) == nil:
		fmt.Fprintln(a.Out, "Файлы отправлены через Taildrop в «Загрузки». Запустите", base+".cmd")
	case mode == "Full":
		return fmt.Errorf("Taildrop не доставил комплект. Файлы сохранены в %s", dir)
	default:
		source := strings.TrimPrefix(string(setupScript), "\uFEFF")
		inline := "& {\n" + source + "\n} -Mode OpenSSHOnly -RequireElevated -LoginUser $env:USERNAME"
		if target != "" && token != "" {
			inline += " -ReportTarget " + powershell.Quote(target) + " -ReportId " + powershell.Quote(token)
		}
		fileList, err := platform.Clipboard(ctx, files, inline)
		switch {
		case fileList:
			fmt.Fprintln(a.Out, "На удалённом рабочем столе нажмите Ctrl+V и запустите", base+".cmd")
		case err == nil:
			fmt.Fprintln(a.Out, "Откройте PowerShell от администратора и вставьте скрипт из буфера обмена.")
		default:
			fmt.Fprintln(a.Out, "Откройте PowerShell от администратора и вставьте этот скрипт:")
			fmt.Fprintln(a.Out, inline)
		}
		// FreeRDP can redirect just the kit directory when clipboard file transfer is unavailable.
		if !fileList && err != nil && runtime.GOOS != "windows" {
			kit = dir
		}
	}
	fmt.Fprintln(a.Out, "Локальный комплект:", dir)
	if err := rdp.Open(ctx, a, cfg, kit); err != nil {
		return err
	}
	return cli.Code(2)
}

func copySetupSMB(ctx context.Context, cfg project.Config, address string, files []string) error {
	conn, err := platform.DialTCP(ctx, address, 445, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	if err := platform.CopySMB(address, files); err == nil {
		return nil
	}
	login, password := cmp.Or(cfg.RDPUser, cfg.User), rdp.Password(cfg, cfg.Passwords)
	if login == "" || password == "" {
		return errors.New("SMB: нет учётных данных Windows")
	}
	domain := ""
	if before, after, ok := strings.Cut(login, "\\"); ok {
		domain, login = before, after
	}
	dialer := smb2.Dialer{Initiator: &smb2.NTLMInitiator{User: login, Password: password, Domain: domain}}
	session, err := dialer.DialContext(ctx, conn)
	if err != nil {
		return err
	}
	defer session.Logoff()
	share, err := session.Mount("C$")
	if err != nil {
		return err
	}
	defer share.Umount()
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := share.WriteFile(`Users\Public\Desktop\`+filepath.Base(path), data, 0600); err != nil {
			return err
		}
	}
	return nil
}
