package vscode

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

var badAlias = regexp.MustCompile(`[^a-zA-Z0-9._-]`)

func sshAlias(dir string) string {
	return badAlias.ReplaceAllString(strings.ReplaceAll(filepath.ToSlash(dir), "@", "_at_"), "_")
}

func syncSSHConfig(home string, cfg project.Config, alias, user string, key bool) error {
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "config")
	return platform.WithFileLock(filepath.Join(dir, "srvx-go.lock"), func() error {
		old, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		value := strings.TrimPrefix(string(old), "\uFEFF")
		nl := defaultNewline
		if i := strings.IndexByte(value, '\n'); i >= 0 {
			nl = "\n"
			if i > 0 && value[i-1] == '\r' {
				nl = "\r\n"
			}
		}
		for _, marker := range []string{"VPS-CONNECT", "SRVX"} {
			suffix := " " + marker + " [" + alias + "]"
			re := regexp.MustCompile(`(?ms)^# BEGIN` + regexp.QuoteMeta(suffix) + `\r?\n.*?^# END` + regexp.QuoteMeta(suffix) + `\r?\n?`)
			value = re.ReplaceAllString(value, "")
		}
		if value = strings.TrimRight(value, "\r\n"); value != "" {
			value += nl + nl
		}
		suffix := " SRVX [" + alias + "]"
		lines := []string{
			"# BEGIN" + suffix, "Host " + sshcmd.Option(alias), "    HostName " + cfg.Server,
			"    User " + sshcmd.Option(user), "    Port " + strconv.Itoa(cfg.Port),
		}
		if key {
			lines = append(lines, "    IdentityFile "+sshcmd.Option(filepath.ToSlash(cfg.Key)), "    IdentitiesOnly yes", "    PreferredAuthentications publickey,password")
		} else {
			lines = append(lines, "    PreferredAuthentications password", "    PubkeyAuthentication no", "    PasswordAuthentication yes")
		}
		lines = append(lines, "    ServerAliveInterval "+strconv.Itoa(cfg.Interval), "    ServerAliveCountMax "+strconv.Itoa(cfg.Count), "# END"+suffix)
		return platform.AtomicWrite(path, []byte(value+strings.Join(lines, nl)+nl), 0600)
	})
}
