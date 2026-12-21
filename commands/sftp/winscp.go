package sftp

import (
	"net"
	"net/url"
	"strconv"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

// Credentials are represented only by paths. /rawsettings must come last.
func winSCPArgs(cfg project.Config, key, passwordFile string) []string {
	addr := (&url.URL{Scheme: "sftp", Host: net.JoinHostPort(cfg.Server, strconv.Itoa(cfg.SSHPort())), User: url.User(cfg.User)}).String()
	args := []string{addr, "/newinstance"}
	if key != "" {
		args = append(args, "/privatekey="+key)
	} else if passwordFile != "" {
		args = append(args, "/passwordsfromfiles", "/password="+passwordFile)
	}
	return append(args, "/rawsettings", "LocalDirectory="+cfg.Dir)
}
