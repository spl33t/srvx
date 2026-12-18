package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/updater"
	"github.com/spl33t/srvx/srvx-go/internal/version"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) > 3 && os.Args[1] == "__private-launch" {
		os.Exit(cli.ExitCode(platform.PrivateLaunch(os.Args[2:])))
	}
	if len(os.Args) == 3 && os.Args[1] == "__cleanup-update" {
		os.Exit(cli.ExitCode(updater.CleanupWorker(os.Args[2])))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if executable, err := updater.Executable(); err == nil {
		if err := updater.CleanupPending(executable); err != nil {
			fmt.Fprintln(os.Stderr, "[!]", err)
		}
	}
	if shouldNotifyUpdate(os.Args[1:]) && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd())) {
		updater.Notify(ctx, os.Stderr, version.Value)
	}
	a := cli.New(os.Stdin, os.Stdout, os.Stderr)
	err := ctx.Err()
	if err == nil {
		err = run(ctx, a, project.DirectoryFromEnv(), os.Args[1:])
	}
	if err != nil {
		if _, ok := err.(cli.Code); !ok && !errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "srvx:", err)
		}
		os.Exit(cli.ExitCode(err))
	}
}

func shouldNotifyUpdate(args []string) bool {
	if os.Getenv("SRVX_UPDATE_CHECK") == "0" || !version.Valid(version.Value) {
		return false
	}
	_, args, err := cli.ParseProject(args)
	if err != nil || cli.RequestsHelp(args) {
		return false
	}
	if len(args) == 0 {
		return true
	}
	switch strings.ToLower(args[0]) {
	case "version", "--version", "-v", "update", "help", "__wait-report":
		return false
	}
	return !strings.HasPrefix(args[0], "__")
}
