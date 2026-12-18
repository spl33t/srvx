package versioncmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

const Help = `srvx version [--json]
srvx --version

Показывает версию, commit, дату сборки, ОС и архитектуру.
Локальные сборки без тега обозначаются dev.`

func Index(_ context.Context, call cli.Invocation) error {
	info := version.Current()
	if len(call.Args) == 1 && call.Args[0] == "--json" {
		return json.NewEncoder(call.Terminal.Out).Encode(info)
	}
	if len(call.Args) != 0 {
		return errors.New("использование: srvx version [--json]")
	}
	_, err := fmt.Fprintf(call.Terminal.Out, "srvx %s (%s/%s)\ncommit: %s\nbuilt: %s\nGo: %s\n", info.Version, info.OS, info.Arch, info.Commit, info.BuiltAt, info.GoVersion)
	return err
}
