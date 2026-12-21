package sshcmd

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type RunCommand func(context.Context, io.Writer, project.Config, Auth, string, io.Reader, io.Writer) error
type CleanCommand func(io.Writer, project.Config, Auth, string)

// Installer holds one remote path and its command. Build it before prompting
// for credentials so a missing root capability is reported immediately.
type Installer struct {
	cfg                         project.Config
	label, path, command, input string
}

func NewInstaller(cfg project.Config, label string, command func(quotedPath string) string) (Installer, error) {
	path := Quote("./.srvx-" + strings.ToLower(label) + "-" + platform.RandomID())
	shell := "bash " + path
	if command != nil {
		shell = command(path)
	}
	shell, input, err := RootCommand(cfg, cfg.Passwords, shell)
	if err != nil {
		return Installer{}, err
	}
	return Installer{cfg: cfg, label: label, path: path, command: shell, input: input}, nil
}

// Execute reuses one authenticated connection. Cleanup also covers partial
// uploads and runs with its own deadline after cancellation.
func (i Installer) Execute(ctx context.Context, feedback io.Writer, auth Auth, body io.Reader, run RunCommand, clean CleanCommand) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	defer clean(feedback, i.cfg, auth, "rm -f -- "+i.path)
	fmt.Fprintf(feedback, "[*] Передаём установщик %s по SSH...\n", i.label)
	err := run(ctx, feedback, i.cfg, auth, "umask 077; cat > "+i.path, body, io.Discard)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("не удалось передать установщик %s: %w", i.label, err)
	}
	fmt.Fprintf(feedback, "[*] Запускаем установку %s на сервере...\n", i.label)
	err = run(ctx, feedback, i.cfg, auth, i.command, strings.NewReader(i.input), feedback)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("установка %s завершилась с ошибкой: %w", i.label, err)
	}
	return nil
}
