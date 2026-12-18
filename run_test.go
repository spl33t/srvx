package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"github.com/spl33t/srvx/srvx-go/internal/testutil"
)

func TestCLIProvidesLoadedProjectToHandler(t *testing.T) {
	const id = "loaded-project-test"
	t.Cleanup(func() { delete(handlers, id) })
	dir := t.TempDir()
	config := "server = \"linux.example.com\"\nuser = \"dev\"\npassword_file = \"custom-passwords.txt\"\n"
	if err := os.WriteFile(filepath.Join(dir, project.Filename), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "custom-passwords.txt"), []byte("SSH=loaded-password\n"), 0600); err != nil {
		t.Fatal(err)
	}
	invoked := false
	handlers[id] = cli.Handler{Run: func(_ context.Context, call cli.Invocation) error {
		invoked = true
		if call.Config.Server != "linux.example.com" || call.Config.User != "dev" || call.Config.Port != 22 || call.Config.Passwords.SSH != "loaded-password" || call.Config.Passwords.Sudo != "loaded-password" {
			t.Fatal("handler received incomplete configuration")
		}
		_, err := call.Terminal.Out.Write([]byte("payload"))
		return err
	}}
	term, out, feedback := testutil.Terminal(t, "")
	call := cli.Invocation{Terminal: term, Dir: dir, ClientOS: runtime.GOOS, Entries: []cli.Entry{{ID: id, Label: id, NeedsConfig: true, Platforms: []string{runtime.GOOS}}}}
	if err := dispatch(t.Context(), call, []string{id}); err != nil || !invoked || out.String() != "payload" {
		t.Fatalf("dispatch: %v, invoked=%v, output=%q", err, invoked, out)
	}
	if strings.Count(feedback.String(), "Загружаем конфигурацию проекта") != 1 || strings.Count(feedback.String(), "Читаем файл паролей") != 1 || strings.Contains(feedback.String(), "loaded-password") {
		t.Fatal("configuration was loaded repeatedly or a password was exposed")
	}
}

func TestCLIInitializesMissingProjectBeforeLoading(t *testing.T) {
	const id = "initialize-project-test"
	original := handlers["init"]
	t.Cleanup(func() { handlers["init"] = original; delete(handlers, id) })
	initialized, invoked := 0, false
	handlers["init"] = cli.Handler{Run: func(_ context.Context, call cli.Invocation) error {
		initialized++
		return project.Write(project.Config{Dir: call.Dir, Server: "linux.example.com", User: "dev", ServerOS: "linux", Port: 22})
	}}
	handlers[id] = cli.Handler{Run: func(_ context.Context, call cli.Invocation) error {
		invoked = call.Config.Server == "linux.example.com" && call.Config.User == "dev"
		return nil
	}}
	term, _, _ := testutil.Terminal(t, "")
	call := cli.Invocation{Terminal: term, Dir: t.TempDir(), ClientOS: runtime.GOOS, Entries: []cli.Entry{{ID: id, Label: id, NeedsConfig: true, Platforms: []string{runtime.GOOS}}}}
	if err := dispatch(t.Context(), call, []string{id}); err != nil || initialized != 1 || !invoked {
		t.Fatalf("initialization: %v, count=%d, invoked=%v", err, initialized, invoked)
	}
}

func TestCLIHelpDoesNotLoadProject(t *testing.T) {
	for name := range handlers {
		for _, flag := range []string{"--help", "-H", "/?"} {
			term, out, feedback := testutil.Terminal(t, "")
			if err := run(t.Context(), term, t.TempDir(), []string{name, flag}); err != nil || out.Len() == 0 || feedback.Len() != 0 {
				t.Fatalf("%s %s loaded a project or started an action: %v, %s", name, flag, err, feedback)
			}
		}
	}
}

func TestCLIHelpHandlesSubcommandsAndEmptyWinRM(t *testing.T) {
	for _, args := range [][]string{{"sish", "install", "--help"}, {"lxqt", "--install", "--help"}, {"winrm"}, {"windows-region", "DE", "help"}} {
		a, out, feedback := testutil.Terminal(t, "")
		if err := run(t.Context(), a, t.TempDir(), args); err != nil || out.Len() == 0 || feedback.Len() != 0 {
			t.Fatalf("help for %q started an action: %v, %s", args, err, feedback)
		}
	}
}

func TestCLIExecPayloadDoesNotBecomeHelp(t *testing.T) {
	dir := t.TempDir()
	if err := project.Write(project.Config{Dir: dir, Server: "windows.example.com", ServerOS: "windows", User: "dev", Port: 22}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ssh", "winrm"} {
		original := handlers[name]
		handler := original
		invoked := false
		handler.Run = func(_ context.Context, call cli.Invocation) error {
			invoked = true
			if !slices.Equal(call.Args, []string{"--exec", "--help"}) {
				t.Fatal("execution payload changed")
			}
			return nil
		}
		handlers[name] = handler
		a, out, _ := testutil.Terminal(t, "")
		err := run(t.Context(), a, dir, []string{name, "--exec", "--help"})
		handlers[name] = original
		if err != nil || !invoked || out.Len() != 0 {
			t.Fatalf("%s execution payload was treated as help: %v", name, err)
		}
	}
}

func TestCLIMenuLoadsProjectWithoutNetwork(t *testing.T) {
	dir := t.TempDir()
	if err := project.Write(project.Config{Dir: dir, Server: "100.72.4.1", ServerOS: "linux", User: "dev", Port: 22, Tailscale: true}); err != nil {
		t.Fatal(err)
	}
	term, out, feedback := testutil.Terminal(t, "0\n")
	if err := run(t.Context(), term, dir, []string{"menu"}); err != nil || !strings.Contains(out.String(), "SSH") {
		t.Fatalf("menu: %v, stdout=%s, stderr=%s", err, out, feedback)
	}
	if strings.Count(feedback.String(), "Загружаем конфигурацию проекта") != 1 || strings.Contains(feedback.String(), "Проверяем доступность сервера") {
		t.Fatal("menu reloaded configuration or prepared a network connection")
	}
}

func TestCLIMenuReportsInvalidConfiguration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, project.Filename), []byte("server = \"linux.example.com\"\nuser = \"dev\"\nport = \"invalid\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	term, out, feedback := testutil.Terminal(t, "0\n")
	if err := run(t.Context(), term, dir, nil); err != nil || strings.Contains(out.String(), "Терминал (SSH)") || !strings.Contains(feedback.String(), "port:") || !strings.Contains(out.String(), "команды подключения скрыты") {
		t.Fatalf("menu hides configuration errors: %v, stdout=%s, stderr=%s", err, out, feedback)
	}
}

func TestDispatchAlwaysProvidesCommandFeedback(t *testing.T) {
	const id = "feedback-test-command"
	defer delete(handlers, id)
	for _, result := range []error{nil, cli.Code(7), context.Canceled} {
		a, out, feedback := testutil.Terminal(t, "")
		handlers[id] = cli.Handler{Run: func(context.Context, cli.Invocation) error {
			_, _ = out.WriteString("payload")
			return result
		}}
		err := dispatch(t.Context(), cli.Invocation{Terminal: a, ClientOS: runtime.GOOS, Entries: []cli.Entry{{ID: id, Label: "Test action", Platforms: []string{runtime.GOOS}}}}, []string{id})
		if cli.ExitCode(err) != cli.ExitCode(result) || out.String() != "payload" || !strings.Contains(feedback.String(), "Test action: запускаем команду") {
			t.Fatalf("command feedback or stdout changed: %v stdout=%s stderr=%s", err, out, feedback)
		}
		if result == nil && !strings.Contains(feedback.String(), "[OK] Test action: команда завершена") {
			t.Fatal("success was silent")
		}
		if result != nil && (!strings.Contains(feedback.String(), "[!] Test action") || strings.Contains(feedback.String(), "[OK]")) {
			t.Fatal("failure or cancellation was silent")
		}
	}
}

func TestLXQtIsOneCommandWithInstallationAliases(t *testing.T) {
	if _, separate := handlers["install-lxqt"]; separate {
		t.Fatal("install-lxqt is still registered as a separate command")
	}
	dir := t.TempDir()
	for _, name := range []string{"lxqt", "desktop", "install-lxqt", "install_lxqt", "installlxqt"} {
		a, out, _ := testutil.Terminal(t, "")
		if err := run(t.Context(), a, dir, []string{name, "--help"}); err != nil || !strings.Contains(out.String(), "srvx lxqt [--install]") {
			t.Fatalf("%s help: %v, %s", name, err, out)
		}
	}
	cfg := project.Config{Dir: dir, Server: "linux.example.com", ServerOS: "linux", User: "dev", Port: 22}
	if err := project.Write(cfg); err != nil {
		t.Fatal(err)
	}
	a, out, _ := testutil.Terminal(t, "0\n")
	if err := run(t.Context(), a, dir, nil); err != nil || strings.Count(out.String(), "Рабочий стол (LXQt)") != 1 || strings.Contains(out.String(), "Установить LXQt/VNC") {
		t.Fatalf("duplicate installation menu: %v, %s", err, out)
	}

	// Installation aliases must reach the unified handler with their original
	// name so an explicit install still forces setup even on an active server.
	original := handlers["lxqt"]
	t.Cleanup(func() { handlers["lxqt"] = original })
	var invoked cli.Invocation
	handlers["lxqt"] = cli.Handler{Run: func(_ context.Context, call cli.Invocation) error {
		invoked = call
		return nil
	}}
	for _, name := range []string{"lxqt", "desktop", "install-lxqt", "install_lxqt", "installlxqt"} {
		if err := run(t.Context(), a, dir, []string{name, "--install"}); err != nil || invoked.Name != name || !slices.Equal(invoked.Args, []string{"--install"}) {
			t.Fatalf("dispatch %s: name %q, args %v, error %v", name, invoked.Name, invoked.Args, err)
		}
	}
}

func TestCommandAliasesAndMenu(t *testing.T) {
	a, out, _ := testutil.Terminal(t, "0\n")
	dir := t.TempDir()
	for _, alias := range []string{"sftp", "code", "mstsc", "desktop", "ensure-access", "region", "setup-ssh"} {
		if err := run(t.Context(), a, dir, []string{"help"}); err != nil || !strings.Contains(out.String(), alias) {
			t.Fatalf("alias %s: %v", alias, err)
		}
		out.Reset()
	}
	if err := run(t.Context(), a, dir, nil); err != nil || strings.Contains(out.String(), "SFTP") ||
		!strings.Contains(out.String(), "[h] Все команды и алиасы") {
		t.Fatalf("menu without configuration: %s (%v)", out, err)
	}
	out.Reset()
	a.Input.Reset(strings.NewReader("h\n"))
	if err := run(t.Context(), a, dir, nil); err != nil || !strings.Contains(out.String(), "SFTP через WinSCP [клиент windows]") ||
		!strings.Contains(out.String(), "rdp, mstsc") || !strings.Contains(out.String(), "[сервер windows]") {
		t.Fatalf("command list from menu without configuration: %s (%v)", out, err)
	}
	cfg := project.Config{Dir: dir, Server: "win.example.com", ServerOS: "windows", Port: 22}
	if err := project.Write(cfg); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	a.Input.Reset(strings.NewReader("0\n"))
	if err := run(t.Context(), a, dir, nil); err != nil || !strings.Contains(out.String(), "RDP") || strings.Contains(out.String(), "SFTP") {
		t.Fatalf("Windows menu without SSH user: %s (%v)", out, err)
	}
}

func TestUnsupportedClientStopsBeforeProjectSetup(t *testing.T) {
	list, err := cli.List([]string{"winscp"})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range list {
		if entry.ID != "winscp" {
			continue
		}
		for _, clientOS := range []string{"linux", "darwin"} {
			term, out, _ := testutil.Terminal(t, "")
			call := cli.Invocation{Terminal: term, Dir: t.TempDir(), ClientOS: clientOS}
			err := execute(t.Context(), call, entry)
			if err == nil || !strings.Contains(err.Error(), "недоступна на "+clientOS) || out.Len() != 0 {
				t.Fatalf("winscp on %s: output %q, error %v", clientOS, out, err)
			}
		}
		return
	}
	t.Fatal("winscp contract is missing")
}
