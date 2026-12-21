package tailscale

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

func openWaitingFile(name string) (io.ReadCloser, func(), error) {
	path := "http://local-tailscaled.sock/localapi/v0/files/" + url.PathEscape(name)
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", "/var/run/tailscale/tailscaled.sock")
	}}}
	request, err := http.NewRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, nil, errors.New("не удалось запросить отчёт Taildrop у Tailscale")
	}
	request.Header.Set("Sec-Tailscale", "localapi")
	response, err := client.Do(request)
	if err != nil {
		return nil, nil, errors.New("не удалось запросить отчёт Taildrop у Tailscale")
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		if response.StatusCode == http.StatusNotFound {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("Taildrop вернул HTTP %d", response.StatusCode)
	}
	return response.Body, func() {
		req, _ := http.NewRequest(http.MethodDelete, path, nil)
		req.Header.Set("Sec-Tailscale", "localapi")
		if response, err := client.Do(req); err == nil {
			_ = response.Body.Close()
		}
	}, nil
}
