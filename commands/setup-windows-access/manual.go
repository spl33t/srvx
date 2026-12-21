package setupwindowsaccess

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

func prepareRDP(ctx context.Context, a *cli.IO, cfg project.Config, mode, address string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[*] Готовим комплект установки для Windows...")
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
	fmt.Fprintln(a.Err, "[OK] Локальный комплект:", dir)
	bundle := setupKit{mode: mode, files: files, dir: dir, base: base, target: target, token: token}
	kit, err := bundle.deliver(ctx, a, cfg, address, kitActions{
		smb: copySetupSMB, send: tailscale.Send, clipboard: platform.Clipboard,
	})
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := rdp.Open(ctx, a, cfg, kit); err != nil {
		return err
	}
	return cli.Code(2)
}

type kitActions struct {
	smb       func(context.Context, io.Writer, project.Config, string, []string) error
	send      func(context.Context, string, []string) error
	clipboard func(context.Context, io.Writer, []string, string) (bool, error)
}

type setupKit struct {
	mode, dir, base string
	files           []string
	target, token   string
}

func (k setupKit) deliver(ctx context.Context, a *cli.IO, cfg project.Config, address string, ops kitActions) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if k.mode == "OpenSSHOnly" && cfg.Tailscale {
		fmt.Fprintln(a.Err, "[*] Копируем комплект на общий рабочий стол Windows через SMB...")
		if err := ops.smb(ctx, a.Err, cfg, address, k.files); err == nil {
			fmt.Fprintln(a.Err, "[OK] Файлы на общем рабочем столе Windows. Запустите", k.base+".cmd")
			return "", nil
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fmt.Fprintln(a.Err, "[!] Не удалось скопировать комплект через SMB. Пробуем Taildrop.")
	}
	if cfg.Tailscale {
		fmt.Fprintln(a.Err, "[*] Передаём комплект через Taildrop...")
		if err := ops.send(ctx, address, k.files); err == nil {
			fmt.Fprintln(a.Err, "[OK] Файлы отправлены через Taildrop в «Загрузки». Запустите", k.base+".cmd")
			return "", nil
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fmt.Fprintln(a.Err, "[!] Не удалось отправить комплект через Taildrop.")
	} else {
		fmt.Fprintln(a.Err, "[*] Tailscale отключён. Передача через SMB и Taildrop пропущена.")
	}
	if k.mode == "Full" {
		return "", fmt.Errorf("скопируйте комплект из %s в одну папку Windows и запустите %s.cmd", k.dir, k.base)
	}
	source := strings.TrimPrefix(string(setupScript), "\uFEFF")
	inline := "& {\n" + source + "\n} -Mode OpenSSHOnly -RequireElevated -LoginUser $env:USERNAME"
	if k.target != "" && k.token != "" {
		inline += " -ReportTarget " + powershell.Quote(k.target) + " -ReportId " + powershell.Quote(k.token)
	}
	fileList, err := ops.clipboard(ctx, a.Err, k.files, inline)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	switch {
	case err != nil:
		fmt.Fprintf(a.Err, "[!] Буфер обмена недоступен. Скопируйте файлы из %s в одну папку Windows и запустите %s.cmd.\n", k.dir, k.base)
		return k.dir, nil
	case fileList:
		fmt.Fprintln(a.Err, "[OK] Файлы скопированы. На удалённом рабочем столе нажмите Ctrl+V и запустите", k.base+".cmd")
	default:
		fmt.Fprintln(a.Err, "[OK] Сценарий скопирован. Откройте PowerShell от администратора и вставьте сценарий из буфера обмена.")
	}
	return "", nil
}

func copySetupSMB(ctx context.Context, feedback io.Writer, cfg project.Config, address string, files []string) error {
	conn, err := platform.DialTCP(ctx, address, 445, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	if write, err := platform.NativeSMBWriter(address); err == nil {
		fmt.Fprintln(feedback, "[*] Пробуем системный вход Windows для SMB...")
		if err := copyDesktop(ctx, files, write); err == nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintln(feedback, "[!] Системное копирование не удалось. Проверяем учётные данные RDP для SMB.")
	}
	login, password := cmp.Or(cfg.RDPUser, cfg.User), rdp.Password(cfg, cfg.Passwords)
	if login == "" || password == "" {
		fmt.Fprintln(feedback, "[!] Для SMB нет сохранённых учётных данных Windows.")
		return errors.New("SMB: нет учётных данных Windows")
	}
	fmt.Fprintln(feedback, "[*] Подключаемся к SMB с учётными данными RDP...")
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
	return copyDesktop(ctx, files, share.WriteFile)
}

func copyDesktop(ctx context.Context, files []string, write platform.SMBWriter) error {
	for _, path := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("прочитать файл комплекта %s: %w", filepath.Base(path), err)
		}
		if err := write(`Users\Public\Desktop\`+filepath.Base(path), data, 0600); err != nil {
			return fmt.Errorf("скопировать %s на общий рабочий стол: %w", filepath.Base(path), err)
		}
	}
	return nil
}
