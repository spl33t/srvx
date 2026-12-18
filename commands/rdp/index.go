package rdp

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

//go:embed files/save_credential.ps1
var credentialScript string

func Index(ctx context.Context, call cli.Invocation) error {
	return Open(ctx, call.Terminal, call.Config, "")
}

func Password(cfg project.Config, p project.Passwords) string {
	if p.RDP != "" {
		return p.RDP
	}
	if strings.EqualFold(cmp.Or(cfg.RDPUser, cfg.User), cfg.User) && cfg.User != "" && p.SSHExplicit != "" {
		return p.SSHExplicit
	}
	return p.Fallback
}

func Open(ctx context.Context, a *cli.IO, cfg project.Config, kit string) error {
	if !cfg.IsWindows() {
		return errors.New("RDP поддерживает Windows-серверы")
	}
	login := cmp.Or(cfg.RDPUser, cfg.User)
	p := cfg.Passwords
	password := Password(cfg, p)
	if password == "" || login == "" {
		fmt.Fprintln(a.Err, "[*] Сохранённые учётные данные RDP не выбраны. Клиент RDP запросит их вручную.")
	} else if p.RDP == "" {
		fmt.Fprintln(a.Err, "[*] Отдельный пароль RDP не задан. Используем подходящий общий или SSH-пароль из файла.")
	} else {
		fmt.Fprintln(a.Err, "[*] Для RDP используем сохранённый пароль RDP.")
	}
	fmt.Fprintln(a.Err, "[*] Открываем клиент RDP...")
	if runtime.GOOS == "windows" {
		source := strings.TrimPrefix(credentialScript, "\uFEFF")
		if password != "" && login != "" {
			script := "& {\n" + source + "\n} -Server " + powershell.Quote(cfg.Server) +
				" -UserName " + powershell.Quote(login)
			cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", powershell.Encode(script))
			cmd.Stdin = strings.NewReader(base64.StdEncoding.EncodeToString([]byte(password)) + "\n")
			cmd.Stdout, cmd.Stderr = a.Err, a.Err
			platform.HideWindow(cmd)
			if err := cmd.Run(); err != nil {
				fmt.Fprintln(a.Err, "[!] RDP запросит пароль:", err)
			}
		}
		if kit != "" {
			drive := filepath.VolumeName(kit)
			data := "full address:s:" + cfg.Server + "\r\nusername:s:" + login + "\r\nredirectclipboard:i:1\r\n"
			if len(drive) == 2 && drive[1] == ':' {
				data += "drivestoredirect:s:" + drive + "\r\n"
			}
			filename := filepath.Join(kit, "srvx.rdp")
			if err := os.WriteFile(filename, []byte(data), 0600); err != nil {
				return err
			}
			return platform.Launch(exec.Command("mstsc.exe", filename))
		}
		return platform.Launch(exec.Command("mstsc.exe", "/v:"+cfg.Server))
	}
	program, err := platform.FindProgram("sdl-freerdp", "/opt/homebrew/bin/sdl-freerdp", "/usr/local/bin/sdl-freerdp", "/usr/bin/sdl-freerdp3", "/usr/bin/sdl3-freerdp3")
	x11 := err != nil
	if err != nil {
		fmt.Fprintln(a.Err, "[*] SDL-клиент FreeRDP не найден. Проверяем клиент X11...")
		program, err = platform.FindProgram("xfreerdp3", "/usr/bin/xfreerdp")
	}
	if err != nil {
		return fmt.Errorf("для RDP установите FreeRDP 3: %w", err)
	}
	fmt.Fprintln(a.Err, "[OK] Найден клиент RDP:", filepath.Base(program))
	host := cfg.Server
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	args := []string{"/v:" + host, "+clipboard"}
	if login != "" {
		args = append(args, "/u:"+login)
	}
	if kit != "" {
		args = append(args, "/drive:srvx,"+kit)
	}
	open := func(cmd *exec.Cmd) error {
		resume := a.PauseFeedback()
		defer resume()
		cmd.Stdin, cmd.Stdout, cmd.Stderr = a.In, os.Stdout, os.Stderr
		if x11 {
			// X11 FreeRDP may request credentials or certificate trust in the terminal.
			return cmd.Run()
		}
		return platform.Launch(cmd)
	}
	if password == "" || login == "" {
		return open(exec.Command(program, args...))
	}
	payload := strings.Join(append(args, "/p:"+password), "\n") + "\n"
	if len(payload) > 4096 || strings.ContainsAny(login+password, "\r\n") {
		return errors.New("FreeRDP: недопустимые учётные данные")
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	if _, err := io.WriteString(writer, payload); err != nil {
		_ = writer.Close()
		return err
	}
	_ = writer.Close()
	cmd := exec.Command(program, "/args-from:fd:3")
	cmd.ExtraFiles = []*os.File{reader}
	return open(cmd)
}
