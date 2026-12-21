//go:build linux || darwin

package rdp

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestX11FreeRDPKeepsStdinAndPassesOptionsPrivately(t *testing.T) {
	program := filepath.Join(t.TempDir(), "xfreerdp3")
	const stub = `#!/bin/sh
set -eu
[ "$#" = 1 ] && [ "$1" = "/args-from:fd:3" ] || exit 10
IFS= read -r answer
[ "$answer" = y ] || exit 11
for expected in '/v:[2001:db8::1]' '+clipboard' '/u:admin' '/drive:srvx,/tmp/a b' '/p:test password'; do
    IFS= read -r line <&3
    [ "$line" = "$expected" ] || exit 12
done
`
	if err := os.WriteFile(program, []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	a, _, _ := testutil.Terminal(t, "")
	in, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if _, err := w.WriteString("y\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	a.In = in
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c := connection{host: "2001:db8::1", login: "admin", password: "test password", folder: "/tmp/a b"}
	if err := launchFreeRDP(ctx, a, program, true, c); err != nil {
		t.Fatal(err)
	}
	c.password = "a\nb"
	if err := launchFreeRDP(ctx, a, program, true, c); err == nil {
		t.Fatal("accepted newline")
	}
}
