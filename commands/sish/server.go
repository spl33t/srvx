package sish

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"strings"

	installdocker "github.com/spl33t/srvx/srvx-go/commands/install-docker"
	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

// These are the published multi-architecture image digests, not floating tags.
const (
	sishImage    = "antoniomika/sish:v4.1.2@sha256:3121e473387d01f9dbd1fc72d5012f79fc1ab5ec970a79b0b494e8d4d03d0b6e"
	tlsImage     = "haproxy:3.2.28-alpine@sha256:eafff59d618230cbbfac285637a1d4e8320b44f36d5fafde41926e86b2bb126e"
	certbotImage = "certbot/certbot:v5.11.0@sha256:4f127fb6dd85678252f90895a50ff724508d0623f159c8c846fb4203a012b430"
)

//go:embed files/* README.md
var files embed.FS

func deployment(o options, key []byte) ([]byte, error) {
	var data bytes.Buffer
	w := tar.NewWriter(&data)
	add := func(name string, body []byte) error {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(body))}); err != nil {
			return err
		}
		_, err := w.Write(body)
		return err
	}
	replace := strings.NewReplacer("@@IP@@", o.ip, "@@SISH_IMAGE@@", sishImage, "@@TLS_IMAGE@@", tlsImage, "@@CERTBOT_IMAGE@@", certbotImage)
	entries, err := fs.ReadDir(files, "files")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		body, err := files.ReadFile("files/" + entry.Name())
		if err != nil {
			return nil, err
		}
		if err := add(entry.Name(), []byte(replace.Replace(strings.ReplaceAll(string(body), "\r\n", "\n")))); err != nil {
			return nil, err
		}
	}
	readme, err := files.ReadFile("README.md")
	if err != nil {
		return nil, err
	}
	if err := add("README.md", []byte(replace.Replace(string(readme)))); err != nil {
		return nil, err
	}
	settings := "PUBLIC_IP=" + sshcmd.Quote(o.ip) + "\nACME_EMAIL=" + sshcmd.Quote(o.email) + "\nKEY_ID=" + fmt.Sprintf("%x", sha256.Sum256(key)) + "\n"
	if err := add("settings", []byte(settings)); err != nil {
		return nil, err
	}
	if err := add("client.pub", key); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func install(ctx context.Context, a *cli.IO, cfg project.Config, o options) error {
	fmt.Fprintln(a.Err, "[*] Извлекаем публичную часть SSH-ключа для авторизации в sish...")
	key, err := sshcmd.AuthorizedKey(cfg)
	if err != nil {
		return err
	}
	archive, err := deployment(o, key)
	if err != nil {
		return err
	}
	name := "./.srvx-sish-" + platform.RandomID() + ".tar"
	runner := "set -eu; payload=$(mktemp -d); trap 'rm -rf -- \"$payload\"' EXIT; tar -xf " + sshcmd.Quote(name) + " -C \"$payload\"; bash \"$payload/setup.sh\" \"$payload\""
	shell, input, err := sshcmd.RootCommand(cfg, cfg.Passwords, "bash -c "+sshcmd.Quote(runner))
	if err != nil {
		return err
	}
	err = sshcmd.WithAuth(ctx, cfg, cfg.Passwords, func(auth sshcmd.Auth) error {
		if err := installdocker.Ensure(ctx, a, cfg, auth); err != nil {
			return err
		}
		fmt.Fprintln(a.Err, "[*] Продолжаем развёртывание sish...")
		defer sshcmd.Clean(a.Err, cfg, auth, "rm -f -- "+sshcmd.Quote(name))
		fmt.Fprintln(a.Err, "[*] Передаём установщик sish по защищённому SSH-соединению...")
		if err := sshcmd.Run(ctx, a.Err, cfg, auth, "umask 077; cat > "+sshcmd.Quote(name), bytes.NewReader(archive), io.Discard); err != nil {
			return err
		}
		fmt.Fprintln(a.Err, "[*] Проверяем VPS и устанавливаем sish, TLS и автоматическое продление...")
		return sshcmd.Run(ctx, a.Err, cfg, auth, shell, strings.NewReader(input), a.Err)
	})
	if err != nil {
		return err
	}
	if err := checkTLS(ctx, a.Err, o.ip, 443); err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[OK] sish установлен. Документация и конфигурация: /opt/sish.")
	fmt.Fprintf(a.Out, "srvx sish 3000\nsrvx sish 5173 --port 8443\n")
	if o.ip != cfg.Server {
		fmt.Fprintf(a.Err, "[*] При публикации добавляйте --ip %s.\n", o.ip)
	}
	return nil
}

func status(ctx context.Context, a *cli.IO, cfg project.Config, o options) error {
	body, err := files.ReadFile("files/status.sh")
	if err != nil {
		return err
	}
	shell, input, err := sshcmd.RootCommand(cfg, cfg.Passwords, "bash -s")
	if err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[*] Проверяем контейнеры, сертификат и таймер продления sish...")
	if err := sshcmd.WithAuth(ctx, cfg, cfg.Passwords, func(auth sshcmd.Auth) error {
		return sshcmd.Run(ctx, a.Err, cfg, auth, shell, io.MultiReader(strings.NewReader(input), bytes.NewReader(body)), a.Out)
	}); err != nil {
		return err
	}
	return checkTLS(ctx, a.Err, o.ip, 443)
}
