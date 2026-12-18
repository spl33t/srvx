package sish

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
)

func requireFreePort(ctx context.Context, address string) error {
	conn, err := (&net.Dialer{Timeout: 500 * time.Millisecond}).DialContext(ctx, "tcp", address)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("локальный порт %s уже занят; остановите приложение или запустите sish без дочерней команды", address)
	}
	return ctx.Err()
}

// waitLocal retries startup failures but never hides an invalid TLS certificate.
func waitLocal(ctx context.Context, address string, timeout time.Duration) (sshcmd.ForwardTarget, string, int, error) {
	readyCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		target, addressURL, status, err := probeLocal(readyCtx, address, nil)
		if err == nil {
			return target, addressURL, status, nil
		}
		var certificateError *tls.CertificateVerificationError
		if errors.As(err, &certificateError) {
			return target, "", 0, err
		}
		lastErr = err
		select {
		case <-readyCtx.Done():
			if ctx.Err() != nil {
				return sshcmd.ForwardTarget{}, "", 0, ctx.Err()
			}
			return sshcmd.ForwardTarget{}, "", 0, fmt.Errorf("приложение %s не запустилось за %s: %w", address, timeout, errors.Join(readyCtx.Err(), lastErr))
		case <-ticker.C:
		}
	}
}

// probeLocal checks the application protocol, not just an open TCP socket.
// HTTPS is tried first because some TLS servers answer plaintext HTTP with 400.
func probeLocal(ctx context.Context, address string, localTLS *tls.Config) (sshcmd.ForwardTarget, string, int, error) {
	if localTLS == nil {
		localTLS = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	transport := &http.Transport{TLSClientConfig: localTLS, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var failures []error
	for _, scheme := range []string{"https", "http"} {
		addressURL := scheme + "://" + address
		request, err := http.NewRequestWithContext(ctx, http.MethodHead, addressURL, nil)
		if err != nil {
			return sshcmd.ForwardTarget{}, "", 0, err
		}
		response, err := client.Do(request)
		if err == nil {
			_ = response.Body.Close()
			target := sshcmd.ForwardTarget{Address: address}
			if scheme == "https" {
				target.TLS = localTLS
			}
			return target, addressURL, response.StatusCode, nil
		}
		if ctx.Err() != nil {
			return sshcmd.ForwardTarget{}, "", 0, ctx.Err()
		}
		var certificateError *tls.CertificateVerificationError
		if errors.As(err, &certificateError) {
			return sshcmd.ForwardTarget{}, "", 0, fmt.Errorf("локальный HTTPS-сертификат не прошёл проверку: %w", err)
		}
		failures = append(failures, err)
	}
	return sshcmd.ForwardTarget{}, "", 0, fmt.Errorf("приложение %s не отвечает по HTTP или HTTPS: %w", address, errors.Join(failures...))
}
