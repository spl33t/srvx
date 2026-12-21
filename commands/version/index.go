package versioncmd

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

func Index(_ context.Context, call cli.Invocation) error {
	info := version.Current()
	if call.Has("--json") {
		return json.NewEncoder(call.Terminal.Out).Encode(info)
	}
	_, err := fmt.Fprintf(call.Terminal.Out, "srvx %s (%s/%s)\ncommit: %s\nbuilt: %s\nGo: %s\n", info.Version, info.OS, info.Arch, info.Commit, info.BuiltAt, info.GoVersion)
	return err
}
