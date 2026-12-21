package cli

import (
	"context"
	"fmt"
	"os/exec"
)

func (a *IO) installer(ctx context.Context, name string) func() error {
	id := map[string]string{"VS Code": "Microsoft.VisualStudioCode", "WinSCP": "WinSCP.WinSCP"}[name]
	if id == "" {
		return nil
	}
	program, err := exec.LookPath("winget")
	if err != nil {
		return nil
	}
	return func() error {
		approved, err := a.Confirm("Установить "+name+" через winget?", false)
		if err != nil {
			return err
		}
		if !approved {
			return fmt.Errorf("%s не установлен", name)
		}
		fmt.Fprintf(a.Err, "[*] Устанавливаем %s через winget...\n", name)
		return a.Execute(ctx, program, "install", "--id", id, "-e", "--accept-package-agreements", "--accept-source-agreements")
	}
}
