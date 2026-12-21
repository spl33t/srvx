package sshcmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func TestInstallerStreamAndCancellationBetweenSteps(t *testing.T) {
	for _, cancelUpload := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		cfg := project.Config{User: "dev", Sudo: true, Passwords: project.Passwords{Sudo: "secret"}}
		payload := []byte{0, 255, 1, 2}
		var status strings.Builder
		var path, steps string
		i, err := NewInstaller(cfg, "sish", func(p string) string { path = p; return "unpack " + p })
		if err != nil {
			t.Fatal(err)
		}
		run := func(_ context.Context, _ io.Writer, _ project.Config, _ Auth, cmd string, in io.Reader, _ io.Writer) error {
			data, err := io.ReadAll(in)
			if err != nil {
				t.Fatal(err)
			}
			switch cmd {
			case "umask 077; cat > " + path:
				steps += "u"
				if !bytes.Equal(data, payload) {
					t.Fatal("corrupt payload")
				}
				if cancelUpload {
					cancel()
				}
			case "sudo -S -p '' -- unpack " + path:
				steps += "r"
				if string(data) != "secret\n" {
					t.Fatal("missing stdin prefix")
				}
			default:
				t.Fatal("unexpected command")
			}
			return nil
		}
		clean := func(_ io.Writer, _ project.Config, _ Auth, shell string) {
			steps += "c"
			if shell != "rm -f -- "+path {
				t.Fatal("wrong cleanup path")
			}
		}
		err = i.Execute(ctx, &status, Auth{}, bytes.NewReader(payload), run, clean)
		want := "urc"
		if cancelUpload {
			want = "uc"
		}
		if steps != want || errors.Is(err, context.Canceled) != cancelUpload || strings.Contains(status.String(), "secret") {
			t.Fatalf("%s %v", steps, err)
		}
	}
}

func TestSudoOptions(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		cmd, input := sudoCommand(project.Passwords{}, fresh)
		if cmd != "sudo -n" || input != "" {
			t.Fatal("unexpected passwordless mode")
		}
		cmd, input = sudoCommand(project.Passwords{Sudo: "private"}, fresh)
		if strings.Contains(cmd, "-k") != fresh || input != "private\n" || strings.Contains(cmd, "private") {
			t.Fatal("incorrect sudo credentials")
		}
	}
}
