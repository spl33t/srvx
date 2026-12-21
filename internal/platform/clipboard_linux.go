package platform

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"strings"
)

func clipboardFiles(ctx context.Context, files []string) error {
	var uris []string
	for _, file := range files {
		uris = append(uris, (&url.URL{Scheme: "file", Path: file}).String())
	}
	return copyLinux(ctx, strings.Join(uris, "\r\n")+"\r\n", true)
}

func clipboardText(ctx context.Context, text string) error { return copyLinux(ctx, text, false) }

func copyLinux(ctx context.Context, data string, files bool) error {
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
		args := clipboard.copy
		if files {
			args = clipboard.file
		}
		cmd := exec.CommandContext(ctx, clipboard.name, args...)
		cmd.Stdin = strings.NewReader(data)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return errors.New("буфер обмена недоступен")
}
