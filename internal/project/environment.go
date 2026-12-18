package project

import (
	"os"
	"strings"
)

// DirectoryFromEnv selects the default project without changing the caller's cwd.
// The global --project flag takes precedence over this default in run.go.
func DirectoryFromEnv() string {
	for _, name := range []string{"SRVX_PROJECT", "PROJECT_DIR"} {
		if value := os.Getenv(name); strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
