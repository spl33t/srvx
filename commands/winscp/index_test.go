package winscp

import (
	"testing"

	"github.com/spl33t/srvx/srvx-go/commands/sftp"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestWinSCPUsesSFTPValidationBeforeLaunching(t *testing.T) {
	a, out, feedback := testutil.Terminal(t, "")
	call := cli.Invocation{Terminal: a}
	want := sftp.Index(t.Context(), call)
	got := Index(t.Context(), call)
	if want == nil || got == nil || got.Error() != want.Error() || out.Len() != 0 || feedback.Len() != 0 {
		t.Fatalf("alias %v, sftp %v", got, want)
	}
}
