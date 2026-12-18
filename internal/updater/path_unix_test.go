//go:build linux || darwin

package updater

import "testing"

func updateTestPath(t *testing.T, path string) string {
	t.Helper()
	return path
}
