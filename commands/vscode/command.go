package vscode

import (
	"errors"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Command() cli.Command {
	return cli.Command{
		Label:        "Открыть в VS Code",
		Description:  "VS Code Remote-SSH",
		Aliases:      []string{"code"},
		Order:        20,
		NeedsSSHUser: true,
		Run:          Index,
		Positionals:  []string{"REMOTE_PATH"},
		Usage:        "[REMOTE_PATH | --update]",
		Flags: []cli.Flag{
			{Name: "--update", Aliases: []string{"-u"}, NoProject: true, Description: "Обновить расширение Remote-SSH без подключения к проекту"},
		},
		Validate: func(o cli.Options) error {
			if o.Has("--update") && len(o.Args) > 0 {
				return errors.New("vscode принимает один путь или --update")
			}
			return nil
		},
	}
}
