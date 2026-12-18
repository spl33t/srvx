package vscode

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

const remoteSSH = "ms-vscode-remote.remote-ssh"
const remoteSSHLabel = "Remote - SSH (" + remoteSSH + ")"

// Only fixed CLI flags and the extension ID are passed to codeCLI; on Windows
// they are interpreted by the installed code.cmd wrapper.
func runCodeCLI(ctx context.Context, a *cli.IO, program string, stream bool, args ...string) ([]byte, error) {
	cmd := codeCLI(ctx, program, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if stream {
		cmd.Stdout = io.MultiWriter(a.Err, &stdout)
		cmd.Stderr = io.MultiWriter(a.Err, &stderr)
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		details := strings.TrimSpace(stderr.String())
		if text := strings.TrimSpace(stdout.String()); text != "" {
			if details != "" {
				details += "\n"
			}
			details += text
		}
		if details != "" {
			return nil, fmt.Errorf("VS Code CLI %s: %w\n%s", strings.Join(args, " "), err, details)
		}
		return nil, fmt.Errorf("VS Code CLI %s: %w (CLI не вывел подробности; проверьте установку VS Code)", strings.Join(args, " "), err)
	}
	if !stream && stderr.Len() > 0 {
		_, _ = a.Err.Write(stderr.Bytes())
	}
	return stdout.Bytes(), nil
}

func hasRemoteSSH(data []byte) bool {
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.EqualFold(strings.TrimSpace(line), remoteSSH) {
			return true
		}
	}
	return false
}

func ensureRemoteSSH(ctx context.Context, a *cli.IO, program string, update bool) error {
	defer a.SetStatus("")
	if !update {
		fmt.Fprintf(a.Err, "[*] Проверяем расширение %s...\n", remoteSSHLabel)
		a.SetStatus("Ожидаем результат проверки расширения " + remoteSSHLabel + "...")
		data, err := runCodeCLI(ctx, a, program, false, "--list-extensions")
		if err != nil {
			return fmt.Errorf("проверить расширение %s: %w", remoteSSHLabel, err)
		}
		if hasRemoteSSH(data) {
			fmt.Fprintf(a.Err, "[OK] Расширение %s установлено.\n", remoteSSHLabel)
			return nil
		}
		fmt.Fprintf(a.Err, "[*] Расширение %s не найдено. Устанавливаем автоматически...\n", remoteSSHLabel)
	} else {
		fmt.Fprintf(a.Err, "[*] Обновляем расширение %s...\n", remoteSSHLabel)
	}
	args := []string{"--install-extension", remoteSSH}
	if update {
		args = append(args, "--force")
	}
	a.SetStatus("Ожидаем завершения установки расширения " + remoteSSHLabel + "...")
	if _, err := runCodeCLI(ctx, a, program, true, args...); err != nil {
		return fmt.Errorf("установить или обновить расширение %s; повторите: code --install-extension %s: %w", remoteSSHLabel, remoteSSH, err)
	}
	fmt.Fprintf(a.Err, "[*] Проверяем результат установки %s...\n", remoteSSHLabel)
	a.SetStatus("Ожидаем результат проверки расширения " + remoteSSHLabel + "...")
	data, err := runCodeCLI(ctx, a, program, false, "--list-extensions")
	if err != nil {
		return fmt.Errorf("проверить результат установки расширения %s: %w", remoteSSHLabel, err)
	}
	if !hasRemoteSSH(data) {
		return fmt.Errorf("расширение %s отсутствует после установки; повторите: code --install-extension %s --force", remoteSSHLabel, remoteSSH)
	}
	fmt.Fprintf(a.Err, "[OK] Расширение %s готово.\n", remoteSSHLabel)
	return nil
}
