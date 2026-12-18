//go:build linux || darwin

package platform

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func HideWindow(*exec.Cmd) {}

func FixPrivateKey(_ context.Context, path string) {
	if IsFile(path) {
		_ = os.Chmod(path, 0600)
	}
}

func CopySMB(string, []string) error { return errors.ErrUnsupported }

func Clipboard(ctx context.Context, files []string, text string) (bool, error) {
	if runtime.GOOS == "darwin" {
		if len(files) > 0 {
			js := `function run(argv) { ObjC.import('AppKit'); const p = $.NSPasteboard.generalPasteboard; p.clearContents; const items = $.NSMutableArray.alloc.init; for (const path of argv) items.addObject($.NSURL.fileURLWithPath(path)); if (!p.writeObjects(items)) throw Error('clipboard'); }`
			args := append([]string{"-l", "JavaScript", "-e", js, "--"}, files...)
			if err := exec.CommandContext(ctx, "osascript", args...).Run(); err == nil {
				return true, nil
			}
		}
		cmd := exec.CommandContext(ctx, "pbcopy")
		cmd.Stdin = strings.NewReader(text)
		return false, cmd.Run()
	}
	for _, clipboard := range []struct {
		name       string
		file, copy []string
	}{
		{"wl-copy", []string{"--type", "text/uri-list"}, nil},
		{"xclip", []string{"-selection", "clipboard", "-t", "text/uri-list"}, []string{"-selection", "clipboard"}},
	} {
		if _, err := exec.LookPath(clipboard.name); err != nil {
			continue
		}
		if len(files) > 0 {
			var uris []string
			for _, file := range files {
				uris = append(uris, (&url.URL{Scheme: "file", Path: file}).String())
			}
			cmd := exec.CommandContext(ctx, clipboard.name, clipboard.file...)
			cmd.Stdin = strings.NewReader(strings.Join(uris, "\r\n") + "\r\n")
			if err := cmd.Run(); err == nil {
				return true, nil
			}
		}
		cmd := exec.CommandContext(ctx, clipboard.name, clipboard.copy...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return false, nil
		}
	}
	return false, errors.New("буфер обмена недоступен")
}
