package rdp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

func Index(ctx context.Context, call cli.Invocation) error {
	return Open(ctx, call.Terminal, call.Config, "")
}

func Password(cfg project.Config, p project.Passwords) string {
	if p.RDP != "" {
		return p.RDP
	}
	if strings.EqualFold(cmp.Or(cfg.RDPUser, cfg.User), cfg.User) && cfg.User != "" && p.SSHExplicit != "" {
		return p.SSHExplicit
	}
	return p.Fallback
}

func Open(ctx context.Context, a *cli.IO, cfg project.Config, kit string) error {
	if !cfg.IsWindows() {
		return errors.New("RDP поддерживает Windows-серверы")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[*] Ищем клиент RDP...")
	c, err := findClient(a.Err)
	if err != nil {
		return err
	}
	return openClient(ctx, a, cfg, kit, c)
}

type connection struct{ host, login, password, folder string }

type client struct {
	name           string
	folderRedirect bool
	interactive    bool
	launch         func(context.Context, *cli.IO, connection) error
}

func openClient(ctx context.Context, a *cli.IO, cfg project.Config, kit string, c client) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fmt.Fprintln(a.Err, "[OK] Найден клиент RDP:", c.name)
	login := cmp.Or(cfg.RDPUser, cfg.User)
	p := cfg.Passwords
	password := Password(cfg, p)
	if password == "" || login == "" {
		password = ""
		fmt.Fprintln(a.Err, "[*] Сохранённые учётные данные RDP не выбраны. Клиент RDP запросит их вручную.")
	} else if p.RDP == "" {
		fmt.Fprintln(a.Err, "[*] Отдельный пароль RDP не задан. Используем подходящий общий или SSH-пароль из файла.")
	} else {
		fmt.Fprintln(a.Err, "[*] Для RDP используем сохранённый пароль RDP.")
	}
	if kit != "" {
		if c.folderRedirect {
			fmt.Fprintln(a.Err, "[*] Подключаем папку комплекта в RDP под именем srvx.")
		} else {
			fmt.Fprintln(a.Err, "[!] Клиент RDP не поддерживает передачу отдельной папки. Скопируйте комплект вручную.")
			kit = ""
		}
	}
	fmt.Fprintln(a.Err, "[*] Запускаем", c.name)
	if c.interactive {
		fmt.Fprintln(a.Err, "[*] Ответьте на запросы клиента в этом терминале. Дождитесь закрытия окна RDP.")
		resume := a.PauseFeedback()
		defer resume()
	}
	err := c.launch(ctx, a, connection{host: cfg.Server, login: login, password: password, folder: kit})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("клиент %s: %w", c.name, err)
	}
	if c.interactive {
		fmt.Fprintln(a.Err, "[OK] Клиент RDP завершил работу.")
	} else {
		fmt.Fprintln(a.Err, "[OK] Клиент RDP запущен. Проверьте подключение в его окне.")
	}
	return nil
}
