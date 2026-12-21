package installopenssh

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestInstallationChecksTargetAndCancellationBeforeConnecting(t *testing.T) {
	a, _, _ := testutil.Terminal(t, "")
	call := cli.Invocation{Terminal: a, Config: project.Config{ServerOS: "linux"}}
	if err := Index(t.Context(), call); err == nil || !strings.Contains(err.Error(), "Windows") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	call.Config.ServerOS = "windows"
	if err := Index(ctx, call); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
