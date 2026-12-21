package rdp

import (
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/powershell"
)

//go:embed files/save_credential.ps1
var credentialScript string

func findClient(_ io.Writer) (client, error) {
	program, err := platform.FindProgram("mstsc.exe")
	if err != nil {
		return client{}, err
	}
	return client{name: "MSTSC", launch: func(ctx context.Context, a *cli.IO, c connection) error {
		source := strings.TrimPrefix(credentialScript, "\uFEFF")
		if c.password != "" && c.login != "" {
			script := "& {\n" + source + "\n} -Server " + powershell.Quote(c.host) +
				" -UserName " + powershell.Quote(c.login)
			cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", powershell.Encode(script))
			cmd.Stdin = strings.NewReader(base64.StdEncoding.EncodeToString([]byte(c.password)) + "\n")
			cmd.Stdout, cmd.Stderr = a.Err, a.Err
			platform.HideWindow(cmd)
			if err := cmd.Run(); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				fmt.Fprintln(a.Err, "[!] RDP запросит пароль:", err)
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return platform.Launch(exec.Command(program, "/v:"+c.host))
	}}, nil
}
