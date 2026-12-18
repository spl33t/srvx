package vscode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func findVSCode() (string, error) {
	if runtime.GOOS == "windows" {
		return platform.FindProgram("Code.exe", platform.ProgramFiles("Microsoft VS Code", "Code.exe")...)
	}
	return platform.FindProgram("code", "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code")
}

const Help = "srvx vscode [REMOTE_PATH]\nsrvx vscode --update"

func WithoutConfig(args []string) bool {
	return wantsUpdate(args)
}

func wantsUpdate(args []string) bool {
	return len(args) > 0 && (strings.EqualFold(args[0], "--update") || strings.EqualFold(args[0], "-u"))
}

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg, args := call.Terminal, call.Config, call.Args
	update := wantsUpdate(args)
	if len(args) > 1 {
		return errors.New("vscode принимает один путь или --update")
	}
	fmt.Fprintln(a.Err, "[*] Ищем VS Code...")
	program, err := findVSCode()
	if err != nil && runtime.GOOS == "windows" {
		if err := a.InstallWithWinget(ctx, "VS Code", "Microsoft.VisualStudioCode"); err != nil {
			return err
		}
		program, err = findVSCode()
	}
	if err != nil {
		return fmt.Errorf("установите VS Code и сделайте CLI code доступным: %w", err)
	}
	fmt.Fprintf(a.Err, "[OK] VS Code найден: %s\n", program)
	if err := ensureRemoteSSH(ctx, a, program, update); err != nil {
		return err
	}
	if update {
		return nil
	}
	if err := project.RequireSSH(cfg); err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[*] Проверяем вход по SSH-ключу для VS Code...")
	key := sshcmd.KeyWorks(ctx, cfg, "exit", io.Discard)
	if key {
		fmt.Fprintln(a.Err, "[OK] Вход по SSH-ключу проверен.")
	} else {
		fmt.Fprintln(a.Err, "[!] Вход по SSH-ключу недоступен. VS Code запросит пароль при подключении.")
	}
	var explicit string
	if len(args) > 0 {
		explicit = args[0]
	}
	user, folder, err := chooseFolder(ctx, a, cfg, key, explicit)
	if err != nil {
		return err
	}
	useKey := key
	if key && !cfg.IsWindows() && user == "root" && cfg.User != "root" {
		root := cfg
		root.User = "root"
		if !sshcmd.KeyWorks(ctx, root, "exit", io.Discard) && cfg.Sudo {
			install := "home=$(getent passwd " + sshcmd.Quote(cfg.User) + " | cut -d: -f6); " +
				"test -r \"$home/.ssh/authorized_keys\" || exit 1; umask 077; install -d -m 700 /root/.ssh && " +
				"cat \"$home/.ssh/authorized_keys\" >> /root/.ssh/authorized_keys && " +
				"sort -u /root/.ssh/authorized_keys -o /root/.ssh/authorized_keys && chmod 600 /root/.ssh/authorized_keys"
			fmt.Fprintln(a.Err, "[*] Настраиваем SSH-ключ для входа root из VS Code...")
			if err := sshcmd.Session(ctx, a, cfg, cfg.Passwords, install, io.Discard); err != nil {
				fmt.Fprintln(a.Err, "[!] Не удалось настроить SSH-ключ для root. Проверяем доступный способ входа:", err)
			}
		}
		useKey = sshcmd.KeyWorks(ctx, root, "exit", io.Discard)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	alias := sshAlias(cfg.Dir)
	fmt.Fprintln(a.Err, "[*] Сохраняем профиль подключения в SSH config...")
	if err := syncSSHConfig(home, cfg, alias, user, useKey); err != nil {
		return fmt.Errorf("сохранить профиль подключения VS Code: %w", err)
	}
	path := "/" + strings.TrimLeft(strings.ReplaceAll(folder, "\\", "/"), "/")
	uri := (&url.URL{Scheme: "vscode-remote", Host: "ssh-remote+" + alias, Path: path}).String()
	fmt.Fprintf(a.Out, "Host Alias: %s\nПапка: %s\n", alias, folder)
	fmt.Fprintln(a.Err, "[*] Открываем удалённую папку в VS Code...")
	if err := platform.Launch(exec.Command(program, "--folder-uri", uri)); err != nil {
		return fmt.Errorf("запустить VS Code: %w", err)
	}
	fmt.Fprintln(a.Err, "[OK] VS Code запущен с удалённой папкой.")
	return nil
}

type loginProfile struct{ user, home string }

func chooseFolder(ctx context.Context, a *cli.IO, cfg project.Config, key bool, explicit string) (string, string, error) {
	if cfg.IsWindows() {
		if explicit != "" {
			return cfg.User, explicit, nil
		}
		folder, err := a.Prompt("Папка на Windows", "C:/Users/"+cfg.User)
		return cfg.User, folder, err
	}
	profiles := []loginProfile{{"root", "/root"}}
	if cfg.User != "root" {
		profiles = append(profiles, loginProfile{cfg.User, "/home/" + cfg.User})
	}
	if key {
		var output strings.Builder
		probe := `for u in root $(ls /home 2>/dev/null); do getent passwd "$u" | cut -d: -f1,6; done`
		if sshcmd.KeyWorks(ctx, cfg, probe, &output) {
			var found []loginProfile
			for line := range strings.SplitSeq(output.String(), "\n") {
				user, home, _ := strings.Cut(strings.TrimSpace(line), ":")
				if project.ValidLogin(user) && strings.HasPrefix(home, "/") {
					found = append(found, loginProfile{user, home})
				}
			}
			if len(found) > 0 {
				profiles = found
			}
		}
	}
	wanted := cfg.User
	if cfg.Sudo {
		wanted = "root"
	}
	choice := 1
	for i, candidate := range profiles {
		if candidate.user == wanted {
			choice = i + 1
		}
		fmt.Fprintf(a.Out, "  [%d] %s (%s)\n", i+1, candidate.user, candidate.home)
	}
	value, err := a.Prompt("Пользователь VS Code", strconv.Itoa(choice))
	if err != nil {
		return "", "", err
	}
	choice, err = strconv.Atoi(value)
	if err != nil || choice < 1 || choice > len(profiles) {
		return "", "", errors.New("неизвестный профиль")
	}
	profile := profiles[choice-1]
	if explicit != "" {
		return profile.user, explicit, nil
	}
	fmt.Fprintf(a.Out, "  [1] %s\n  [2] /\n  [3] Другая папка\n", profile.home)
	value, err = a.Prompt("Папка", "1")
	if err != nil {
		return "", "", err
	}
	switch value {
	case "1":
		return profile.user, profile.home, nil
	case "2":
		return profile.user, "/", nil
	case "3":
		folder, err := a.Prompt("Путь", profile.home)
		return profile.user, folder, err
	default:
		return "", "", errors.New("неизвестный вариант папки")
	}
}
