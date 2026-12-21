package setupwindowsaccess

import (
	"context"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/tailscale"
)

var reportID = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)

func readMarker(cfg project.Config) string {
	data, err := os.ReadFile(filepath.Join(cfg.Dir, ".srvx-ssh-setup"))
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")), "\n")
	if len(lines) == 2 && lines[0] == cfg.Server && reportID.MatchString(lines[1]) {
		return lines[1]
	}
	return ""
}

func PrepareReport(ctx context.Context, cfg project.Config, errs io.Writer) (string, string) {
	if !cfg.Tailscale {
		return "", ""
	}
	exe, err := tailscale.Program()
	if err != nil {
		return "", ""
	}
	data, err := exec.CommandContext(ctx, exe, "ip", "-4").Output()
	if err != nil {
		return "", ""
	}
	ip := strings.TrimSpace(string(data))
	addr, err := netip.ParseAddr(ip)
	if err != nil || !netip.MustParsePrefix("100.64.0.0/10").Contains(addr) {
		return "", ""
	}
	token := platform.RandomID()
	if err := platform.AtomicWrite(filepath.Join(cfg.Dir, ".srvx-ssh-setup"), []byte(cfg.Server+"\n"+token+"\n"), 0600); err != nil {
		fmt.Fprintln(errs, "Не удалось подготовить возврат USER:", err)
		return "", ""
	}
	if self, err := os.Executable(); err == nil {
		cmd := exec.Command(self, "--project", cfg.Dir, "__wait-report")
		platform.HideWindow(cmd)
		if cmd.Start() == nil {
			_ = cmd.Process.Release()
		}
	}
	return ip, token
}

func WaitReport(ctx context.Context, dir string, errs io.Writer) error {
	limit := time.NewTimer(30 * time.Minute)
	defer limit.Stop()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	original, err := project.Read(dir)
	if err != nil {
		return err
	}
	token := readMarker(original)
	for token != "" {
		cfg, err := project.Read(dir)
		if err != nil || cfg.Server != original.Server || readMarker(cfg) != token {
			return err
		}
		if err := ImportReport(&cfg, errs); err != nil || readMarker(cfg) == "" {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-limit.C:
			return nil
		case <-tick.C:
		}
	}
	return nil
}

// ImportReport applies a pending Windows SSH setup report to the loaded project.
func ImportReport(cfg *project.Config, errs io.Writer) error {
	return importReport(cfg, errs, tailscale.WaitingFile)
}

func importReport(cfg *project.Config, errs io.Writer, waitingFile func(string) ([]byte, func(), error)) error {
	if !cfg.IsWindows() {
		return nil
	}
	token := readMarker(*cfg)
	if token == "" {
		return nil
	}
	name := "srvx-ssh-user-" + token + ".txt"
	data, remove, err := waitingFile(name)
	if err != nil {
		fmt.Fprintf(errs, "[!] Логин из отчёта не сохранён. %v. Повторим проверку позже.\n", err)
		return nil
	}
	if data == nil {
		return nil
	}
	user := strings.TrimSpace(string(data))
	if !project.ValidSSHSetupUser(user) {
		fmt.Fprintln(errs, "[!] Отчёт Taildrop содержит недопустимый логин. Настройки не изменены.")
		return nil
	}
	return project.WithLock(cfg.Dir, func() error {
		current, err := project.Read(cfg.Dir)
		if err != nil {
			return err
		}
		if current.Server != cfg.Server || readMarker(current) != token {
			return nil
		}
		if current.User == "" {
			if err := project.WriteUser(current, user); err != nil {
				return err
			}
			fmt.Fprintln(errs, "[OK] USER автоматически получен через Taildrop.")
			current.User = user
		}
		cfg.User = current.User
		remove()
		return os.Remove(filepath.Join(cfg.Dir, ".srvx-ssh-setup"))
	})
}
