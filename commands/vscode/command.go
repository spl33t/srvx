package vscode

import (
	"errors"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

type Args struct {
	Update     bool
	RemotePath string
}

func Command() cli.Definition[Args] {
	return cli.Definition[Args]{
		Meta: cli.Meta{
			Label:        "Открыть в VS Code",
			Description:  "VS Code Remote-SSH",
			Aliases:      []string{"code"},
			Order:        20,
			NeedsSSHUser: true,
			Usage:        "[REMOTE_PATH | --update]",
		},
		Bind: func(f *cli.Flags, o *Args) {
			f.Argument(&o.RemotePath, "REMOTE_PATH")
			f.Bool(&o.Update, cli.Switch{Name: "--update", Aliases: []string{"-u"}, NoProject: true, Description: "Обновить расширение Remote-SSH без подключения к проекту"})
		},
		Validate: func(o Args) error {
			if o.Update && o.RemotePath != "" {
				return errors.New("vscode принимает один путь или --update")
			}
			return nil
		},
		Run: Index,
	}
}
