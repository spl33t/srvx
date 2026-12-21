package platform

import (
	"context"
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

// NativeSMBWriter uses the current Windows session for the administrative share.
func NativeSMBWriter(host string) (SMBWriter, error) {
	root := `\\` + host + `\C$`
	return func(path string, data []byte, mode os.FileMode) error {
		return os.WriteFile(filepath.Join(root, path), data, mode)
	}, nil
}

func clipboardFiles(ctx context.Context, files []string) error {
	list := make([]string, len(files))
	for i, path := range files {
		list[i] = powershell.Quote(path)
	}
	cmd := "$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; $items = New-Object Collections.Specialized.StringCollection; " +
		"$items.AddRange([string[]]@(" + strings.Join(list, ",") + ")); [Windows.Forms.Clipboard]::SetFileDropList($items)"
	return exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Sta", "-EncodedCommand", powershell.Encode(cmd)).Run()
}

func clipboardText(ctx context.Context, text string) error {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Sta", "-EncodedCommand",
		powershell.Encode("$ErrorActionPreference='Stop'; [Console]::InputEncoding=[Text.Encoding]::UTF8; Set-Clipboard -Value ([Console]::In.ReadToEnd())"))
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func ProgramFiles(appName, name string) []string {
	return []string{
		filepath.Join(os.Getenv("ProgramFiles"), appName, name),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), appName, name),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", appName, name),
	}
}
