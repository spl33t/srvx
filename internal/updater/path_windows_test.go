package updater

import (
	"testing"

	"golang.org/x/sys/windows"
)

// Exercise the real update and cleanup through a Windows 8.3 alias even when
// the developer's TEMP directory happens to use its full path.
func updateTestPath(t *testing.T, path string) string {
	t.Helper()
	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	short := make([]uint16, 32768)
	n, err := windows.GetShortPathName(long, &short[0], uint32(len(short)))
	if err != nil || n == 0 || int(n) >= len(short) {
		t.Fatalf("resolve Windows short path: %v", err)
	}
	return windows.UTF16ToString(short[:n])
}
