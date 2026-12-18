package sshcmd

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

type fixture struct {
	cfg                                    project.Config
	root                                   string
	signer                                 ssh.Signer
	clientSigner                           ssh.Signer
	connections, passwords, keys, commands atomic.Int32
	acceptKey                              bool
	noStdin                                bool
	ptys                                   atomic.Int32
	execute                                func(string, []byte) (string, int)
	listener                               net.Listener
	mu                                     sync.Mutex
	conns                                  []net.Conn
}

func newFixture(t *testing.T, acceptKey bool) *fixture {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	_, clientPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientSigner, err := ssh.NewSignerFromKey(clientPrivate)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{root: t.TempDir(), signer: signer, clientSigner: clientSigner, acceptKey: acceptKey, listener: listener}
	dir := t.TempDir()
	key, err := ssh.MarshalPrivateKey(clientPrivate, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	keyName := filepath.Join(dir, "key")
	if err := os.WriteFile(keyName, pem.EncodeToMemory(key), 0600); err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().(*net.TCPAddr)
	f.cfg = project.Config{Dir: dir, Server: "127.0.0.1", ServerOS: "linux", User: "fixture", Port: addr.Port, Key: keyName, PasswordFile: filepath.Join(dir, "password.txt")}
	if err := project.Write(f.cfg); err != nil {
		t.Fatal(err)
	}
	f.cfg, err = project.Load(dir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	f.execute = func(cmd string, in []byte) (string, int) {
		switch cmd {
		case "exit255":
			return "", 255
		case "exit42":
			return "", 42
		case "echo-input":
			return string(in), 0
		case "first":
			return "FIRST", 0
		default:
			return "OK", 0
		}
	}
	config := &ssh.ServerConfig{
		BannerCallback: func(ssh.ConnMetadata) string { return "FIXTURE SSH BANNER\n" },
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			f.keys.Add(1)
			if f.acceptKey && equalKey(key, f.clientSigner.PublicKey()) {
				return nil, nil
			}
			return nil, errors.New("fixture key rejected")
		},
		PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			f.passwords.Add(1)
			if string(p) == "fixture-password" {
				return nil, nil
			}
			return nil, errors.New("fixture password rejected")
		},
	}
	config.AddHostKey(signer)
	go func() {
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			f.connections.Add(1)
			f.mu.Lock()
			f.conns = append(f.conns, raw)
			f.mu.Unlock()
			go func() {
				server, chans, requests, err := ssh.NewServerConn(raw, config)
				if err != nil {
					_ = raw.Close()
					return
				}
				defer server.Close()
				go f.handleRequests(requests)
				for pending := range chans {
					if pending.ChannelType() != "session" {
						_ = pending.Reject(ssh.UnknownChannelType, "fixture")
						continue
					}
					channel, requests, err := pending.Accept()
					if err != nil {
						return
					}
					go f.handleSession(channel, requests)
				}
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, conn := range f.conns {
			_ = conn.Close()
		}
	})
	return f
}
func (f *fixture) context(t *testing.T) context.Context {
	return WithSettings(t.Context(), Settings{HostKeyCallback: ssh.FixedHostKey(f.signer.PublicKey()), Secret: func(string) (string, error) { return "fixture-password", nil }})
}
func (f *fixture) handleSession(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for request := range requests {
		switch request.Type {
		case "pty-req", "window-change":
			if request.Type == "pty-req" {
				f.ptys.Add(1)
			}
			_ = request.Reply(true, nil)
		case "subsystem":
			var payload struct{ Name string }
			_ = ssh.Unmarshal(request.Payload, &payload)
			if payload.Name != "sftp" {
				_ = request.Reply(false, nil)
				return
			}
			_ = request.Reply(true, nil)
			server, err := sftp.NewServer(channel, sftp.WithServerWorkingDirectory(f.root))
			if err != nil {
				return
			}
			_ = server.Serve()
			_ = server.Close()
			return
		case "exec", "shell":
			var payload struct{ Command string }
			if request.Type == "exec" {
				_ = ssh.Unmarshal(request.Payload, &payload)
			}
			_ = request.Reply(true, nil)
			f.commands.Add(1)
			if payload.Command == "wait" {
				for range requests {
				}
				return
			}
			var in []byte
			if !f.noStdin {
				in, _ = io.ReadAll(channel)
			}
			text, status := f.execute(payload.Command, in)
			_, _ = io.WriteString(channel, text)
			_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(status)}))
			return
		default:
			_ = request.Reply(false, nil)
		}
	}
}
func (f *fixture) handleRequests(requests <-chan *ssh.Request) {
	for req := range requests {
		_ = req.Reply(req.Type == "keepalive@openssh.com", nil)
	}
}

func TestNativeConnectionReuseAndRemoteExit255(t *testing.T) {
	f := newFixture(t, false)
	t.Setenv("PATH", t.TempDir()) // No external SSH/SCP executable is available.
	console, displayed, progress := testutil.Terminal(t, "")
	calls := 0
	err := WithAuth(WithTerminal(f.context(t), console), f.cfg, project.Passwords{SSH: "fixture-password"}, func(auth Auth) error {
		calls++
		var out bytes.Buffer
		if err := Run(t.Context(), io.Discard, f.cfg, auth, "first", nil, &out); err != nil || out.String() != "FIRST" {
			return fmt.Errorf("first: %v %s", err, &out)
		}
		err := Run(t.Context(), io.Discard, f.cfg, auth, "exit255", nil, io.Discard)
		var remote *RemoteError
		if !errors.As(err, &remote) || cli.ExitCode(err) != 255 {
			t.Fatalf("exit 255 was not a remote failure: %v", err)
		}
		return Run(t.Context(), io.Discard, f.cfg, auth, "first", nil, io.Discard)
	})
	if err != nil || calls != 1 || f.connections.Load() != 1 || f.passwords.Load() != 1 || f.keys.Load() < 1 || f.commands.Load() != 3 {
		t.Fatalf("reuse: %v, callbacks %d, connections %d, passwords %d, commands %d", err, calls, f.connections.Load(), f.passwords.Load(), f.commands.Load())
	}
	for _, message := range []string{"Подключаемся по SSH", "FIXTURE SSH BANNER", "Пробуем SSH-ключ", "Вход по SSH-ключу не удался", "Пробуем SSH-пароль из файла паролей", "вход выполнен по паролю"} {
		if !strings.Contains(progress.String(), message) {
			t.Fatalf("missing progress %q: %s", message, progress)
		}
	}
	if displayed.Len() != 0 || strings.Contains(progress.String(), "fixture-password") {
		t.Fatalf("progress leaked to stdout or exposed the password: stdout=%q stderr=%q", displayed, progress)
	}
}
func TestNativeUsesSSHKeyLoadedWithProject(t *testing.T) {
	f := newFixture(t, true)
	for _, path := range []string{f.cfg.Key, filepath.Join(f.cfg.Dir, project.Filename)} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	public, err := AuthorizedKey(f.cfg)
	if err != nil || !bytes.Equal(public, ssh.MarshalAuthorizedKey(f.clientSigner.PublicKey())) {
		t.Fatal("public key extraction reread the key file")
	}
	console, out, progress := testutil.Terminal(t, "")
	err = WithAuth(WithTerminal(f.context(t), console), f.cfg, project.Passwords{SSH: "fixture-password"}, func(auth Auth) error {
		return Run(t.Context(), console.Err, f.cfg, auth, "first", nil, out)
	})
	if err != nil || out.String() != "FIRST" || f.passwords.Load() != 0 {
		t.Fatalf("loaded key was not used for authentication: %v", err)
	}
	if !strings.Contains(progress.String(), "вход выполнен по ключу") || strings.Contains(progress.String(), "Читаем SSH-ключ") {
		t.Fatal("key was read again after the project was loaded")
	}
}

func TestNativeWindowsScriptReusesManualAuthenticationAndCleans(t *testing.T) {
	for _, code := range []int{0, 7, 255} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			f := newFixture(t, false)
			f.cfg.ServerOS = "windows"
			f.cfg.Key = ""
			name := filepath.Join(t.TempDir(), "script with spaces.ps1")
			if err := os.WriteFile(name, []byte("fixture script"), 0600); err != nil {
				t.Fatal(err)
			}
			f.execute = func(cmd string, in []byte) (string, int) {
				fields := strings.Fields(cmd)
				remote := fields[6]
				if !strings.HasPrefix(cmd, "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File ") || !strings.Contains(cmd, "-CheckOnly") {
					return "bad command", 90
				}
				data, err := os.ReadFile(filepath.Join(f.root, remote))
				if err != nil || string(data) != "fixture script" {
					return "bad upload", 91
				}
				return "WINDOWS_OK", code
			}
			prompts := 0
			ctx := WithSettings(t.Context(), Settings{HostKeyCallback: ssh.FixedHostKey(f.signer.PublicKey()), Secret: func(string) (string, error) { prompts++; return "fixture-password", nil }})
			var out bytes.Buffer
			err := WindowsScript(ctx, io.Discard, f.cfg, project.Passwords{}, name, []string{"-CheckOnly"}, &out)
			entries, _ := os.ReadDir(f.root)
			if cli.ExitCode(err) != code || len(entries) != 0 || prompts != 1 || f.connections.Load() != 1 || f.commands.Load() != 1 {
				t.Fatalf("script: %v, files %d, prompts %d, connections %d, output %s", err, len(entries), prompts, f.connections.Load(), &out)
			}
		})
	}
}
func TestNativeStoredPasswordCanBeCorrectedOnce(t *testing.T) {
	for _, corrected := range []bool{true, false} {
		t.Run(strconv.FormatBool(corrected), func(t *testing.T) {
			f := newFixture(t, false)
			f.cfg.Key = ""
			console, out, progress := testutil.Terminal(t, "")
			prompts := 0
			ctx := WithSettings(t.Context(), Settings{Terminal: console, HostKeyCallback: ssh.FixedHostKey(f.signer.PublicKey()), Secret: func(string) (string, error) {
				prompts++
				if !strings.Contains(progress.String(), "SSH-пароль не принят сервером") {
					t.Error("password rejection was not reported before asking again")
				}
				if corrected {
					return "fixture-password", nil
				}
				return "wrong-manual", nil
			}})
			err := WithAuth(ctx, f.cfg, project.Passwords{SSH: "wrong-saved"}, func(auth Auth) error { return Run(ctx, io.Discard, f.cfg, auth, "first", nil, out) })
			if (err == nil) != corrected || prompts != 1 || f.passwords.Load() != 2 || f.connections.Load() != 1 {
				t.Fatalf("password correction: %v prompts=%d attempts=%d connections=%d", err, prompts, f.passwords.Load(), f.connections.Load())
			}
			if corrected && out.String() != "FIRST" {
				t.Fatalf("command output changed: %q", out)
			}
			if !corrected && (!strings.Contains(progress.String(), "Вход по SSH-паролю не удался") || strings.Contains(progress.String(), "[OK] SSH: вход выполнен")) {
				t.Fatalf("final authentication failure was not reported: %s", progress)
			}
			for _, secret := range []string{"wrong-saved", "wrong-manual", "fixture-password"} {
				if strings.Contains(progress.String(), secret) || strings.Contains(out.String(), secret) {
					t.Fatalf("password leaked in output: %s", secret)
				}
			}
			t.Logf("Authentication progress:\n%s", progress)
		})
	}
}
func TestNativeProbeUsesStoredCredentialsAndNeverPrompts(t *testing.T) {
	f := newFixture(t, false)
	f.cfg.Passwords = project.Passwords{SSH: "fixture-password"}
	console, displayed, progress := testutil.Terminal(t, "")
	ctx := WithSettings(t.Context(), Settings{Terminal: console, HostKeyCallback: ssh.FixedHostKey(f.signer.PublicKey()), Secret: func(string) (string, error) { t.Error("probe prompted"); return "", errors.New("unexpected prompt") }})
	var out bytes.Buffer
	if err := Probe(ctx, f.cfg, "first", &out); err != nil || out.String() != "FIRST" {
		t.Fatalf("probe: %v %s", err, &out)
	}
	if f.connections.Load() != 1 || f.passwords.Load() != 1 {
		t.Fatal("probe did not reuse authentication")
	}
	f.cfg.Key = ""
	f.cfg.PasswordFile = ""
	f.cfg.Passwords = project.Passwords{}
	if err := Probe(ctx, f.cfg, "first", io.Discard); !errors.Is(err, ErrNoCredentials) {
		t.Fatalf("missing credentials: %v", err)
	}
	if displayed.Len() != 0 || strings.Contains(progress.String(), "fixture-password") {
		t.Fatalf("automatic probe feedback missing or credentials exposed: stdout=%q stderr=%q", displayed, progress)
	}
}

func TestSSHReportsMissingAndEmptyCredentialsBeforeManualInput(t *testing.T) {
	for _, missing := range []bool{true, false} {
		t.Run(strconv.FormatBool(missing), func(t *testing.T) {
			f := newFixture(t, false)
			console, out, progress := testutil.Terminal(t, "")
			if !missing {
				if err := os.WriteFile(f.cfg.PasswordFile, []byte("SSH=placeholder\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			config := fmt.Sprintf("server = \"127.0.0.1\"\nserver_os = \"windows\"\nuser = \"fixture\"\nport = %d\nssh_key = \"absent-key\"\nauto_sudo = false\n", f.cfg.Port)
			if err := os.WriteFile(filepath.Join(f.cfg.Dir, project.Filename), []byte(config), 0600); err != nil {
				t.Fatal(err)
			}
			message := "пуст или не содержит заполненных паролей"
			if missing {
				message = "Файл паролей, указанный в конфиге, не найден"
			}
			ctx := WithSettings(t.Context(), Settings{HostKeyCallback: ssh.FixedHostKey(f.signer.PublicKey()), Secret: func(string) (string, error) {
				if !strings.Contains(progress.String(), message) || !strings.Contains(progress.String(), "SSH-ключ, указанный в конфиге, не найден") {
					t.Errorf("silent credential fallback before prompt: %s", progress)
				}
				return "fixture-password", nil
			}})
			cfg, err := project.Load(f.cfg.Dir, console.Err)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(f.cfg.Dir, project.Filename)); err != nil {
				t.Fatal(err)
			}
			if !missing {
				if err := os.Remove(cfg.PasswordFile); err != nil {
					t.Fatal(err)
				}
			}
			err = Index(ctx, cli.Invocation{Terminal: console, Dir: f.cfg.Dir, Config: cfg, Args: []string{"--exec", "first"}})
			if err != nil || out.String() != "FIRST" || f.connections.Load() != 1 || f.passwords.Load() != 1 {
				t.Fatalf("manual fallback failed: %v stdout=%s stderr=%s", err, out, progress)
			}
			if strings.Contains(progress.String(), "fixture-password") {
				t.Fatal("password leaked into feedback")
			}
			t.Logf("CLI feedback:\n%s", progress)
		})
	}
}
func TestNativeCancellation(t *testing.T) {
	f := newFixture(t, true)
	ctx, cancel := context.WithCancel(f.context(t))
	done := make(chan error, 1)
	go func() {
		done <- WithAuth(ctx, f.cfg, project.Passwords{}, func(auth Auth) error { return Run(ctx, io.Discard, f.cfg, auth, "wait", nil, io.Discard) })
	}()
	end := time.After(3 * time.Second)
	for f.commands.Load() == 0 {
		select {
		case <-end:
			t.Fatal("command did not start")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancellation did not close session")
	}
}
func TestKnownHostsRecordsNewAndRejectsChangedKey(t *testing.T) {
	f := newFixture(t, true)
	name := filepath.Join(t.TempDir(), ".ssh", "known_hosts")
	verify := hostVerifier(name, io.Discard)
	addr := f.listener.Addr()
	host := addr.String()
	if err := verify(host, addr, f.signer.PublicKey()); err != nil {
		t.Fatal(err)
	}
	if err := verify(host, addr, f.signer.PublicKey()); err != nil {
		t.Fatal(err)
	}
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	other, _ := ssh.NewSignerFromKey(key)
	if err := verify(host, addr, other.PublicKey()); err == nil {
		t.Fatal("changed host key accepted")
	}
	data, err := os.ReadFile(name)
	if err != nil || bytes.Count(data, []byte("\n")) != 1 {
		t.Fatalf("known_hosts: %v %q", err, data)
	}
}
func TestNativeEncryptedPrivateKey(t *testing.T) {
	f := newFixture(t, true)
	data, err := os.ReadFile(f.cfg.Key)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.ParseRawPrivateKey(data)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "fixture", []byte("key-phrase"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.cfg.Key, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	f.cfg, err = project.Load(f.cfg.Dir, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.cfg.Key); err != nil {
		t.Fatal(err)
	}
	prompts := 0
	ctx := WithSettings(t.Context(), Settings{HostKeyCallback: ssh.FixedHostKey(f.signer.PublicKey()), Secret: func(string) (string, error) { prompts++; return "key-phrase", nil }})
	if err := WithAuth(ctx, f.cfg, project.Passwords{}, func(auth Auth) error { return Run(ctx, io.Discard, f.cfg, auth, "first", nil, io.Discard) }); err != nil || prompts != 1 {
		t.Fatalf("encrypted key: %v, prompts=%d", err, prompts)
	}
}
func TestNativeBatchInputIsNotAttachedToPTY(t *testing.T) {
	f := newFixture(t, true)
	payload := []byte{'a', 0, 255, '\n'}
	var out bytes.Buffer
	err := WithAuth(f.context(t), f.cfg, project.Passwords{}, func(auth Auth) error {
		return Run(t.Context(), io.Discard, f.cfg, auth, "echo-input", bytes.NewReader(payload), &out)
	})
	if err != nil || !bytes.Equal(out.Bytes(), payload) || f.ptys.Load() != 0 {
		t.Fatalf("binary stdin/out changed: %v, %v, PTYs=%d", err, out.Bytes(), f.ptys.Load())
	}
}
func TestNativeSessionProgressKeepsCommandOutputClean(t *testing.T) {
	f := newFixture(t, true)
	f.cfg.ServerOS = "windows"
	for _, cmd := range []string{"command-with-secret-argument", "exit255"} {
		console, out, progress := testutil.Terminal(t, "")
		err := Session(f.context(t), console, f.cfg, project.Passwords{}, cmd, out)
		if !strings.Contains(progress.String(), "Пробуем SSH-ключ") || !strings.Contains(progress.String(), "Выполняем команду на сервере") {
			t.Fatalf("silent execution: %s", progress)
		}
		if cmd == "exit255" {
			if cli.ExitCode(err) != 255 || out.Len() != 0 || !strings.Contains(progress.String(), "Команда завершилась с кодом 255") {
				t.Fatalf("remote failure: %v stdout=%q stderr=%q", err, out, progress)
			}
		} else if err != nil || out.String() != "OK" || strings.Contains(progress.String(), cmd) {
			t.Fatalf("command output or private arguments exposed: %v stdout=%q stderr=%q", err, out, progress)
		}
	}
}
func TestNativeSudoUsesStdinAndFallsBackToUserShell(t *testing.T) {
	for _, denied := range []bool{false, true} {
		t.Run(strconv.FormatBool(denied), func(t *testing.T) {
			f := newFixture(t, true)
			f.cfg.Sudo = true
			f.execute = func(cmd string, in []byte) (string, int) {
				if strings.Contains(cmd, "-- true") {
					if string(in) != "sudo-fixture\n" {
						return "invalid sudo input", 92
					}
					if denied {
						return "", 1
					}
					return "", 0
				}
				if denied && cmd != "" {
					return "expected ordinary shell", 93
				}
				if !denied && (!strings.Contains(cmd, " -i -- ") || string(in) != "sudo-fixture\n") {
					return "expected login sudo", 94
				}
				return "SHELL_OK", 0
			}
			a, out, errs := testutil.Terminal(t, "")
			err := Session(f.context(t), a, f.cfg, project.Passwords{Sudo: "sudo-fixture"}, "", out)
			if err != nil || out.String() != "SHELL_OK" || f.connections.Load() != 1 || f.commands.Load() != 2 {
				t.Fatalf("sudo: %v output=%s commands=%d", err, out, f.commands.Load())
			}
			if denied && !strings.Contains(errs.String(), "обычную сессию") {
				t.Fatalf("missing sudo fallback message: %s", errs)
			}
		})
	}
}
func TestNativeWindowsCleanupFailureIsReported(t *testing.T) {
	f := newFixture(t, true)
	f.cfg.ServerOS = "windows"
	source := filepath.Join(t.TempDir(), "script.ps1")
	if err := os.WriteFile(source, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	f.execute = func(cmd string, _ []byte) (string, int) {
		name := strings.Fields(cmd)[6]
		path := filepath.Join(f.root, name)
		if err := os.Remove(path); err != nil {
			return err.Error(), 95
		}
		if err := os.Mkdir(path, 0700); err != nil {
			return err.Error(), 96
		}
		if err := os.WriteFile(filepath.Join(path, "child"), []byte("fixture"), 0600); err != nil {
			return err.Error(), 97
		}
		return "COMMAND_OK", 0
	}
	var out bytes.Buffer
	err := WindowsScript(f.context(t), io.Discard, f.cfg, project.Passwords{}, source, nil, &out)
	if err == nil || !strings.Contains(err.Error(), "не удалось удалить") || out.String() != "COMMAND_OK" {
		t.Fatalf("cleanup failure hidden: %v output=%s", err, &out)
	}
}
func TestNativeTTYConsole(t *testing.T) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		t.Skip("run compiled test binary with a terminal")
	}
	for _, command := range []string{"", "first"} {
		t.Run(fmt.Sprintf("command=%q", command), func(t *testing.T) {
			f := newFixture(t, true)
			f.noStdin = true
			f.execute = func(string, []byte) (string, int) { return "TTY_OK", 0 }
			a := cli.New(os.Stdin, io.Discard, io.Discard)
			var out bytes.Buffer
			err := a.Action(f.context(t), "SSH console", func() error {
				return Session(f.context(t), a, f.cfg, project.Passwords{}, command, &out)
			})
			wantPTY := int32(0)
			if command == "" {
				wantPTY = 1
			}
			if err != nil || out.String() != "TTY_OK" || f.ptys.Load() != wantPTY {
				t.Fatalf("console: %v output=%s PTYs=%d", err, &out, f.ptys.Load())
			}
		})
	}
}
