package sish

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"golang.org/x/net/websocket"
)

// This opt-in test needs an installed VPS. It creates temporary tunnels only;
// it never restarts the host, Docker, or unrelated services.
func TestLiveSish(t *testing.T) {
	dir := os.Getenv("SRVX_SISH_TEST_PROJECT")
	if dir == "" {
		t.Skip("set SRVX_SISH_TEST_PROJECT to a project with an installed sish VPS")
	}
	cfg, err := project.Load(dir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := project.ValidateSishIP(cfg.Server); err != nil {
		t.Fatal(err)
	}
	ctx := sshcmd.WithTerminal(t.Context(), cli.New(os.Stdin, io.Discard, os.Stderr))
	ip := cfg.Server
	admin := cfg
	cfg.Port, cfg.User = 2222, "srvx"
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "SRVX_SISH_TEST %s %s %s", r.URL.Path, r.Header.Get("X-Forwarded-Proto"), r.Host)
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(7 * time.Second):
		}
		fmt.Fprint(w, "data: second\n\n")
	})
	mux.Handle("/socket", websocket.Server{
		Handshake: func(config *websocket.Config, _ *http.Request) error {
			config.Protocol = []string{"vite-hmr"}
			return nil
		},
		Handler: func(ws *websocket.Conn) {
			defer ws.Close()
			for {
				var message string
				if websocket.Message.Receive(ws, &message) != nil {
					return
				}
				if websocket.Message.Send(ws, message) != nil {
					return
				}
			}
		},
	})
	app := httptest.NewServer(mux)
	defer app.Close()
	local := strings.TrimPrefix(app.URL, "http://")
	tunnel := func(remotePort int) func() {
		t.Helper()
		run, cancel := context.WithCancel(ctx)
		ready, done := make(chan struct{}), make(chan error, 1)
		go func() {
			done <- sshcmd.ReverseTunnel(run, cfg, net.JoinHostPort(ip, fmt.Sprint(remotePort)), sshcmd.ForwardTarget{Address: local}, os.Stderr, func() { close(ready) })
		}()
		select {
		case <-ready:
		case err := <-done:
			cancel()
			t.Fatalf("tunnel: %v", err)
		case <-time.After(20 * time.Second):
			cancel()
			t.Fatal("tunnel did not bind")
		}
		closed := false
		stop := func() {
			if closed {
				return
			}
			closed = true
			cancel()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("tunnel did not stop")
			}
		}
		t.Cleanup(stop)
		return stop
	}
	stopRoot := tunnel(80)
	stopPort := tunnel(8443)
	client := &http.Client{Timeout: 15 * time.Second}
	for _, port := range []int{443, 8443} {
		base := publicURL(ip, port)
		t.Run(fmt.Sprint(port), func(t *testing.T) {
			response, err := client.Get(base + "/absolute/path?query=1")
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			if response.StatusCode != 200 || !strings.Contains(string(body), "SRVX_SISH_TEST /absolute/path https ") {
				t.Fatalf("HTTP %d: %s", response.StatusCode, body)
			}
			if len(response.TLS.PeerCertificates[0].IPAddresses) == 0 {
				t.Fatal("certificate has no IP SAN")
			}
			// An IP literal sends an empty SNI, while the standard verifier still
			// validates the IP SAN against the operating system's trust store.
			conn, err := (&tls.Dialer{Config: &tls.Config{ServerName: ip, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", net.JoinHostPort(ip, fmt.Sprint(port)))
			if err != nil {
				t.Fatal(err)
			}
			conn.Close()
			start := time.Now()
			response, err = client.Get(base + "/events")
			if err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(response.Body)
			line, err := reader.ReadString('\n')
			if err != nil || line != "data: first\n" || time.Since(start) >= 1800*time.Millisecond {
				response.Body.Close()
				t.Fatalf("SSE buffering: %q %v %s", line, err, time.Since(start))
			}
			_, _ = reader.ReadString('\n')
			line, err = reader.ReadString('\n')
			response.Body.Close()
			if err != nil || line != "data: second\n" {
				t.Fatalf("idle SSE connection closed: %q %v", line, err)
			}
			config, err := websocket.NewConfig(strings.Replace(base, "https:", "wss:", 1)+"/socket", base)
			if err != nil {
				t.Fatal(err)
			}
			config.Protocol = []string{"vite-hmr"}
			config.Dialer = &net.Dialer{Timeout: 8 * time.Second}
			ws, err := websocket.DialConfig(config)
			if err != nil {
				t.Fatal(err)
			}
			defer ws.Close()
			if err := ws.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
				t.Fatal(err)
			}
			message := `{"type":"update","updates":[]}`
			if err := websocket.Message.Send(ws, message); err != nil {
				t.Fatal(err)
			}
			var received string
			if err := websocket.Message.Receive(ws, &received); err != nil || received != message {
				t.Fatalf("HMR websocket: %q %v", received, err)
			}
		})
	}
	// The loopback TCP listener is plaintext. TLS belongs to HAProxy, not to
	// sish's arbitrary TCP forwards; prove that with the actual deployment.
	rawTLS := "output=$(timeout 3 openssl s_client -connect 127.0.0.1:8443 -verify_return_error -verify_ip " + ip + " -noservername </dev/null 2>&1); result=$?; test \"$result\" -ne 0 && printf '%s' \"$output\" | grep -Eiq 'wrong version number|packet length too long|record layer failure'"
	if err := sshcmd.Probe(ctx, admin, rawTLS, io.Discard); err != nil {
		t.Fatalf("TCP listener unexpectedly handled TLS or test failed: %v", err)
	}
	if err := sshcmd.ReverseTunnel(ctx, cfg, net.JoinHostPort(ip, "9000"), sshcmd.ForwardTarget{Address: local}, os.Stderr, nil); err == nil {
		t.Fatal("forbidden TCP port was accepted")
	}
	if err := sshcmd.ReverseTunnel(ctx, cfg, net.JoinHostPort(ip, "80"), sshcmd.ForwardTarget{Address: local}, os.Stderr, nil); err == nil {
		t.Fatal("occupied route was accepted")
	}
	if os.Getenv("SRVX_SISH_RENEW_TEST") == "1" {
		testLiveRenewal(t, ctx, admin, client, publicURL(ip, 8443))
	}
	stopRoot()
	stopPort()
	for _, port := range []int{443, 8443} {
		response, err := client.Get(publicURL(ip, port))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if strings.Contains(string(body), "SRVX_SISH_TEST") {
			t.Fatal("route survived disconnected client")
		}
	}
	// Reusing a disconnected address must work without changing VPS config.
	tunnel(8443)()
}

func TestLiveViteHMR(t *testing.T) {
	dir, viteDir := os.Getenv("SRVX_SISH_TEST_PROJECT"), os.Getenv("SRVX_SISH_VITE_DIR")
	if dir == "" || viteDir == "" {
		t.Skip("set SRVX_SISH_TEST_PROJECT and SRVX_SISH_VITE_DIR for a running Vite fixture on 39656")
	}
	cfg, err := project.Load(dir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := project.ValidateSishIP(cfg.Server); err != nil {
		t.Fatal(err)
	}
	var ready struct {
		Token string `json:"token"`
	}
	data, err := os.ReadFile(filepath.Join(viteDir, "ready.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &ready); err != nil || ready.Token == "" {
		t.Fatal("Vite fixture has no websocket token")
	}
	ctx, cancel := context.WithCancel(sshcmd.WithTerminal(t.Context(), cli.New(os.Stdin, io.Discard, os.Stderr)))
	defer cancel()
	cfg.Port, cfg.User = 2222, "srvx"
	bound, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- sshcmd.ReverseTunnel(ctx, cfg, net.JoinHostPort(cfg.Server, "8445"), sshcmd.ForwardTarget{Address: "127.0.0.1:39656"}, os.Stderr, func() { close(bound) })
	}()
	select {
	case <-bound:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(20 * time.Second):
		t.Fatal("Vite tunnel timeout")
	}
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("Vite tunnel did not close")
		}
	}()
	base := publicURL(cfg.Server, 8445)
	client := &http.Client{Timeout: 8 * time.Second}
	for _, path := range []string{"/", "/@vite/client", "/main.ts"} {
		response, err := client.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != 200 {
			t.Fatalf("Vite %s: %d", path, response.StatusCode)
		}
	}
	config, err := websocket.NewConfig(strings.Replace(base, "https:", "wss:", 1)+"/?token="+ready.Token, base)
	if err != nil {
		t.Fatal(err)
	}
	config.Protocol = []string{"vite-hmr"}
	ws, err := websocket.DialConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetDeadline(time.Now().Add(12 * time.Second))
	var message struct {
		Type    string `json:"type"`
		Updates []struct {
			Path string `json:"path"`
		} `json:"updates"`
	}
	if err := websocket.JSON.Receive(ws, &message); err != nil || message.Type != "connected" {
		t.Fatalf("Vite connection: %s %v", message.Type, err)
	}
	main := filepath.Join(viteDir, "main.ts")
	original, err := os.ReadFile(main)
	if err != nil {
		t.Fatal(err)
	}
	defer os.WriteFile(main, original, 0600)
	if err := os.WriteFile(main, append(original, []byte(fmt.Sprintf("\n// HMR test %d\n", time.Now().UnixNano()))...), 0600); err != nil {
		t.Fatal(err)
	}
	for {
		if err := websocket.JSON.Receive(ws, &message); err != nil {
			t.Fatal(err)
		}
		if message.Type == "update" {
			for _, update := range message.Updates {
				if update.Path == "/main.ts" {
					t.Log("real Vite module update received through public WSS")
					return
				}
			}
		}
	}
}

func testLiveRenewal(t *testing.T, ctx context.Context, cfg project.Config, client *http.Client, base string) {
	t.Helper()
	response, err := client.Get(base)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	before := response.TLS.PeerCertificates[0].SerialNumber.String()
	config, _ := websocket.NewConfig(strings.Replace(base, "https:", "wss:", 1)+"/socket", base)
	config.Protocol = []string{"vite-hmr"}
	ws, err := websocket.DialConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	command := "cd /opt/sish && docker compose run --rm --no-deps certbot renew --force-renewal --quiet && bash /opt/sish/sync-cert.sh"
	root, input, err := sshcmd.RootCommand(cfg, cfg.Passwords, "bash -c "+sshcmd.Quote(command))
	if err != nil {
		t.Fatal(err)
	}
	err = sshcmd.WithAuth(ctx, cfg, cfg.Passwords, func(auth sshcmd.Auth) error {
		return sshcmd.Run(ctx, os.Stderr, cfg, auth, root, strings.NewReader(input), os.Stderr)
	})
	if err != nil {
		t.Fatal(err)
	}
	// The old websocket must still work after the TLS worker reload.
	_ = ws.SetDeadline(time.Now().Add(5 * time.Second))
	if err := websocket.Message.Send(ws, "after-renewal"); err != nil {
		t.Fatal(err)
	}
	var reply string
	if err := websocket.Message.Receive(ws, &reply); err != nil || reply != "after-renewal" {
		t.Fatalf("active websocket lost during renewal: %s %v", reply, err)
	}
	client.CloseIdleConnections()
	response, err = client.Get(base)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	after := response.TLS.PeerCertificates[0].SerialNumber.String()
	if before == after {
		t.Fatal("renewed certificate was not loaded")
	}
	t.Logf("real production renewal and live certificate pickup: %s → %s", before, after)
}
