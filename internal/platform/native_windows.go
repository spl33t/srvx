package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spl33t/srvx/srvx-go/internal/powershell"
	"golang.org/x/sys/windows"
)

func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func FixPrivateKey(ctx context.Context, path string) {
	if !IsFile(path) {
		return
	}
	_ = exec.CommandContext(ctx, "icacls.exe", path, "/inheritance:r").Run()
	_ = exec.CommandContext(ctx, "icacls.exe", path, "/remove:g", "*S-1-5-32-545").Run()
	if user := os.Getenv("USERNAME"); user != "" {
		_ = exec.CommandContext(ctx, "icacls.exe", path, "/grant:r", user+":(R)").Run()
	}
}

func CopySMB(host string, files []string) error {
	desktop := `\\` + host + `\C$\Users\Public\Desktop`
	if _, err := os.Stat(desktop); err != nil {
		return err
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(desktop, filepath.Base(path)), data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func Clipboard(ctx context.Context, files []string, text string) (bool, error) {
	if len(files) > 0 {
		list := make([]string, len(files))
		for i, path := range files {
			list[i] = powershell.Quote(path)
		}
		cmd := "Add-Type -AssemblyName System.Windows.Forms; $items = New-Object Collections.Specialized.StringCollection; " +
			"$items.AddRange([string[]]@(" + strings.Join(list, ",") + ")); [Windows.Forms.Clipboard]::SetFileDropList($items)"
		if err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Sta", "-EncodedCommand", powershell.Encode(cmd)).Run(); err == nil {
			return true, nil
		}
	}
	if text == "" {
		return false, errors.New("буфер обмена недоступен")
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Sta", "-EncodedCommand",
		powershell.Encode("[Console]::InputEncoding=[Text.Encoding]::UTF8; Set-Clipboard -Value ([Console]::In.ReadToEnd())"))
	cmd.Stdin = strings.NewReader(text)
	return false, cmd.Run()
}
