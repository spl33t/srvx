package sftp

import (
	"context"
	"fmt"
	"io"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type credentials struct{ key, password string }

func Index(ctx context.Context, call cli.Invocation) error {
	a, cfg := call.Terminal, call.Config
	if err := project.RequireSSH(cfg); err != nil {
		return err
	}
	program, err := a.FindProgram(ctx, clientName, findClient)
	if err != nil {
		return err
	}
	login, err := chooseLogin(ctx, a.Err, cfg, func() bool {
		return sshcmd.KeyWorks(ctx, cfg, "exit", io.Discard)
	}, func() (string, error) {
		return clientKey(ctx, a, program, cfg)
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "[*] Запускаем %s для SFTP...\n", clientName)
	if err := launchClient(ctx, program, cfg, login); err != nil {
		return fmt.Errorf("запустить %s: %w", clientName, err)
	}
	fmt.Fprintf(a.Err, "[OK] Запуск %s запрошен. Подключение проверьте в окне приложения.\n", clientName)
	return nil
}

func chooseLogin(ctx context.Context, feedback io.Writer, cfg project.Config, probe func() bool, prepareKey func() (string, error)) (credentials, error) {
	if err := ctx.Err(); err != nil {
		return credentials{}, err
	}
	if cfg.Key == "" {
		fmt.Fprintln(feedback, "[*] SSH-ключ для SFTP не задан.")
	} else {
		fmt.Fprintln(feedback, "[*] Проверяем вход по SSH-ключу для SFTP...")
		ok := probe()
		if err := ctx.Err(); err != nil {
			return credentials{}, err
		}
		if ok {
			fmt.Fprintln(feedback, "[OK] Вход по SSH-ключу проверен. Готовим ключ для SFTP.")
			key, err := prepareKey()
			if ctx.Err() != nil {
				return credentials{}, ctx.Err()
			}
			if err == nil && key != "" {
				fmt.Fprintln(feedback, "[OK] Для SFTP выбран SSH-ключ.")
				return credentials{key: key}, nil
			}
			fmt.Fprintln(feedback, "[!] Не удалось подготовить ключ PPK для WinSCP. Переходим к паролю.")
		} else {
			fmt.Fprintln(feedback, "[!] Проверка входа по ключу не прошла. Переходим к паролю.")
		}
	}
	if cfg.Passwords.SSH != "" {
		fmt.Fprintln(feedback, "[*] Передаём клиенту SFTP сохранённый пароль.")
	} else {
		fmt.Fprintln(feedback, "[*] Сохранённого пароля нет. Введите его в окне клиента SFTP.")
	}
	return credentials{password: cfg.Passwords.SSH}, nil
}
