package region

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestRegionConsole(t *testing.T) {
	testutil.RunPTY(t, regionConsole, []testutil.Exchange{
		{Prompt: "REGION_PLAN", Keys: "n\r"},
		{Prompt: "REGION_INTERRUPT", Keys: "\x03"},
		{Prompt: "REGION_LOCAL", Keys: "local\r"},
	})
}

type promptEvents struct{ count int }

func (p *promptEvents) Write(b []byte) (int, error) {
	if string(b) == ": " {
		p.count++
		switch p.count {
		case 1:
			fmt.Println("REGION_PLAN")
		case 2:
			fmt.Println("REGION_INTERRUPT")
		}
	}
	return len(b), nil
}

func regionConsole(t *testing.T) {
	a := cli.New(os.Stdin, os.Stdout, &promptEvents{})
	call := cli.Invocation{Config: project.Config{ServerOS: "windows", Server: "example.org"}, Terminal: a}
	connect := func(func(remote) error) error { t.Fatal("decline or interrupt must not connect"); return nil }
	options := testutil.Options(t, Command(), "DE")
	ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt)
	defer stop()
	if err := a.Action(ctx, "REGION_PLAN", func() error { return runRegion(ctx, call, options, connect) }); err != nil {
		t.Fatal(err)
	}
	options = Args{}
	err := a.Action(ctx, "REGION_INTERRUPT", func() error { return runRegion(ctx, call, options, connect) })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected interruption, got %v, signal %v", err, ctx.Err())
	}
	fmt.Println("REGION_LOCAL")
	line, err := a.Prompt("Local", "")
	if err != nil || line != "local" {
		t.Fatalf("input after cancellation %q %v", line, err)
	}
}
