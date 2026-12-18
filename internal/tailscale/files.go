package tailscale

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func WaitingFile(name string) ([]byte, func()) {
	if runtime.GOOS != "linux" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, nil
		}
		path := filepath.Join(home, "Downloads", name)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil
		}
		return data, func() { _ = os.Remove(path) }
	}
	path := "http://local-tailscaled.sock/localapi/v0/files/" + url.PathEscape(name)
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/tailscale/tailscaled.sock")
	}}}
	request, err := http.NewRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, nil
	}
	request.Header.Set("Sec-Tailscale", "localapi")
	response, err := client.Do(request)
	if err != nil {
		return nil, nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 256))
	if err != nil {
		return nil, nil
	}
	return data, func() {
		req, _ := http.NewRequest(http.MethodDelete, path, nil)
		req.Header.Set("Sec-Tailscale", "localapi")
		if response, err := client.Do(req); err == nil {
			_ = response.Body.Close()
		}
	}
}

func Send(ctx context.Context, target string, files []string) error {
	exe, err := Program()
	if err != nil {
		return err
	}
	if strings.Contains(target, ":") {
		target = "[" + target + "]"
	}
	for _, path := range files {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, exe, "file", "cp", "--name="+filepath.Base(path), "-", target+":")
		cmd.Stdin = file
		err = cmd.Run()
		_ = file.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
