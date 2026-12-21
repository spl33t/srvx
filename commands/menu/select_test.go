package menu

import (
	"strings"
	"testing"

	lxqt "github.com/spl33t/srvx/srvx-go/commands/lxqt"
	rdp "github.com/spl33t/srvx/srvx-go/commands/rdp"
	sftp "github.com/spl33t/srvx/srvx-go/commands/sftp"
	winscp "github.com/spl33t/srvx/srvx-go/commands/winscp"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestMenuFiltersClientAndServerIndependently(t *testing.T) {
	list, err := cli.List(map[string]cli.Command{"winscp": winscp.Command().Register(), "sftp": sftp.Command().Register(), "rdp": rdp.Command().Register(), "lxqt": lxqt.Command().Register()})
	if err != nil {
		t.Fatal(err)
	}
	for i := range list {
		if list[i].ID == "winscp" {
			list[i].Hidden = false
		}
	}
	dir := t.TempDir()
	cfg := project.Config{Dir: dir, Server: "win.example.com", ServerOS: "windows", User: "admin", Port: 22}
	if err := project.Write(cfg); err != nil {
		t.Fatal(err)
	}
	for _, client := range []string{"windows", "darwin", "linux"} {
		term, out, _ := testutil.Terminal(t, "0\n")
		if _, err := selectCommand(term, dir, cfg, client, list); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		if strings.Contains(text, "Файлы (WinSCP)") != (client == "windows") ||
			!strings.Contains(text, "Файлы (SFTP)") || !strings.Contains(text, "Рабочий стол Windows (RDP)") ||
			strings.Contains(text, "Рабочий стол (LXQt)") {
			t.Fatalf("menu for %s client with Windows server:\n%s", client, text)
		}
	}
}
