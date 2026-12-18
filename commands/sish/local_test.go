package sish

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWaitLocalAllowsApplicationToStart(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })}
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(150 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
			_ = server.Serve(listener)
		case <-t.Context().Done():
		}
	}()
	defer func() {
		_ = server.Close()
		_ = listener.Close()
		<-done
	}()
	target, url, status, err := waitLocal(t.Context(), listener.Addr().String(), 3*time.Second)
	if err != nil || status != http.StatusNoContent || target.Address != listener.Addr().String() || url != "http://"+listener.Addr().String() {
		t.Fatalf("application startup was not awaited: %s %d %v", url, status, err)
	}
}

func TestWaitLocalHonorsTimeoutCancellationAndCertificates(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if _, _, _, err := waitLocal(t.Context(), listener.Addr().String(), 50*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("startup timeout lost: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, _, err := waitLocal(ctx, listener.Addr().String(), time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("startup cancellation lost: %v", err)
	}
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("untrusted server accepted") }))
	app.Config.ErrorLog = log.New(io.Discard, "", 0)
	app.StartTLS()
	defer app.Close()
	_, _, _, err = waitLocal(t.Context(), app.Listener.Addr().String(), time.Second)
	var certificateError *tls.CertificateVerificationError
	if !errors.As(err, &certificateError) {
		t.Fatalf("startup hid a certificate error: %v", err)
	}
}

func TestChildApplicationRequiresUnusedPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	defer listener.Close()
	if err := requireFreePort(t.Context(), address); err == nil {
		t.Fatal("an existing application could be published instead of the child")
	}
	_ = listener.Close()
	if err := requireFreePort(t.Context(), address); err != nil {
		t.Fatalf("unused port rejected: %v", err)
	}
}

func TestLocalApplicationProtocolDetection(t *testing.T) {
	for _, https := range []bool{false, true} {
		app := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodHead {
				t.Error("probe must not download the application")
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		app.Config.ErrorLog = log.New(io.Discard, "", 0)
		var config *tls.Config
		if https {
			app.StartTLS()
			roots := x509.NewCertPool()
			roots.AddCert(app.Certificate())
			config = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
		} else {
			app.Start()
		}
		defer app.Close()
		address := app.Listener.Addr().String()
		target, addressURL, status, err := probeLocal(t.Context(), address, config)
		if err != nil || target.Address != address || (target.TLS != nil) != https || addressURL != app.URL || status != 404 {
			t.Fatalf("wrong local protocol: url=%s status=%d TLS=%v err=%v", addressURL, status, target.TLS != nil, err)
		}
	}
}

func TestLocalHTTPSRejectsUntrustedCertificate(t *testing.T) {
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("untrusted TLS request reached the application") }))
	app.Config.ErrorLog = log.New(io.Discard, "", 0)
	app.StartTLS()
	defer app.Close()
	_, _, _, err := probeLocal(t.Context(), app.Listener.Addr().String(), nil)
	var certificateError *tls.CertificateVerificationError
	if !errors.As(err, &certificateError) {
		t.Fatalf("untrusted HTTPS must not fall back to plaintext: %v", err)
	}
}

func TestLocalOpenPortDoesNotCountAsWorkingApplication(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "not HTTP\r\n")
			_ = conn.Close()
		}
	}()
	if _, _, _, err := probeLocal(t.Context(), listener.Addr().String(), nil); err == nil || !strings.Contains(err.Error(), "не отвечает") {
		t.Fatalf("an open non-HTTP port must not be reported as ready: %v", err)
	}
}
