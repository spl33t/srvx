//go:build linux || darwin

package rdp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
)

func findClient(feedback io.Writer) (client, error) {
	program, err := platform.FindProgram("sdl-freerdp", "/opt/homebrew/bin/sdl-freerdp", "/usr/local/bin/sdl-freerdp", "/usr/bin/sdl-freerdp3", "/usr/bin/sdl3-freerdp3")
	x11 := err != nil
	if err != nil {
		fmt.Fprintln(feedback, "[*] SDL-клиент FreeRDP не найден. Проверяем клиент X11...")
		program, err = platform.FindProgram("xfreerdp3", "/usr/bin/xfreerdp")
	}
	if err != nil {
		return client{}, fmt.Errorf("для RDP установите FreeRDP 3: %w", err)
	}
	return client{name: filepath.Base(program), folderRedirect: true, interactive: x11, launch: func(ctx context.Context, a *cli.IO, c connection) error {
		return launchFreeRDP(ctx, a, program, x11, c)
	}}, nil
}

func launchFreeRDP(ctx context.Context, a *cli.IO, program string, x11 bool, c connection) error {
	login, password, kit := c.login, c.password, c.folder
	host := c.host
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
	open := func(args []string, extra ...*os.File) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var cmd *exec.Cmd
		if x11 {
			cmd = exec.CommandContext(ctx, program, args...)
		} else {
			cmd = exec.Command(program, args...)
		}
		cmd.ExtraFiles = extra
		cmd.Stdin, cmd.Stdout, cmd.Stderr = a.In, os.Stderr, os.Stderr
		if x11 {
			return cmd.Run()
		}
		return platform.Launch(cmd)
	}
	if password == "" || login == "" {
		return open(args)
	}
	payload := strings.Join(append(args, "/p:"+password), "\n") + "\n"
	if len(payload) > 4096 || strings.ContainsAny(login+password+kit+host, "\r\n") {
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
	return open([]string{"/args-from:fd:3"}, reader)
}
