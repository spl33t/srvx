package project

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/platform"
)

type Passwords struct {
	SSH, SSHExplicit, Sudo, RDP, Fallback string
}

func readPasswords(path string, feedback io.Writer) (Passwords, error) {
	var p Passwords
	if feedback == nil {
		feedback = os.Stderr
	}
	if path == "" {
		fmt.Fprintln(feedback, "[!] Файл паролей не указан. Сохранённые пароли недоступны.")
		return p, nil
	}
	fmt.Fprintln(feedback, "[*] Читаем файл паролей...")
	fmt.Fprintln(feedback, "    Путь:", path)
	data, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(feedback, "[!] Файл паролей, указанный в конфиге, не найден. Сохранённые пароли недоступны.")
		return p, nil
	}
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return p, fmt.Errorf("нет прав на чтение файла паролей %s: %w", path, err)
		}
		return p, fmt.Errorf("не удалось открыть файл паролей %s: %w", path, err)
	}
	defer data.Close()
	scanner := bufio.NewScanner(data)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimPrefix(scanner.Text(), "\uFEFF")
		if strings.HasPrefix(strings.TrimSpace(line), "#") || strings.TrimSpace(line) == "" {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			if p.Fallback == "" && line != "placeholder" {
				p.Fallback = line
			}
			continue
		}
		if value == "placeholder" {
			value = ""
		}
		switch strings.ToUpper(strings.TrimSpace(name)) {
		case "SSH", "SSH_PASSWORD":
			p.SSHExplicit = value
			p.SSH = value
		case "USER":
			p.SSH = value
		case "SUDO", "SUDO_PASSWORD", "ROOT":
			p.Sudo = value
		case "RDP", "RDP_PASSWORD":
			p.RDP = value
		default:
			fmt.Fprintf(feedback, "[!] Файл паролей, строка %d: неизвестный параметр. Строка пропущена.\n", lineNumber)
		}
	}
	if err := scanner.Err(); err != nil {
		return Passwords{}, fmt.Errorf("не удалось прочитать файл паролей %s: %w", path, err)
	}
	p.SSH = cmp.Or(p.SSH, p.Fallback)
	p.Sudo = cmp.Or(p.Sudo, cmp.Or(p.Fallback, p.SSH))
	p.SSH = cmp.Or(p.SSH, p.Sudo)
	if p.SSH == "" && p.Sudo == "" && p.RDP == "" {
		fmt.Fprintln(feedback, "[!] Файл паролей пуст или не содержит заполненных паролей.")
	} else {
		fmt.Fprintln(feedback, "[OK] Файл паролей прочитан.")
	}
	for _, password := range []struct{ name, value string }{{"SSH", p.SSH}, {"sudo", p.Sudo}, {"RDP", cmp.Or(p.RDP, p.Fallback)}} {
		if password.value == "" {
			fmt.Fprintf(feedback, "    %s: сохранённый пароль не задан.\n", password.name)
		} else {
			fmt.Fprintf(feedback, "    %s: сохранённый пароль доступен.\n", password.name)
		}
	}
	return p, nil
}

const passwordTemplate = `# Пароли для srvx. Заполните только нужные строки.
# Одна строка без ключа используется для SSH, SUDO и RDP.
# Для разных паролей используйте ключи ниже.
# RDP использует SSH-пароль, если RDP_PASSWORD не заполнен и логин тот же.
SSH=placeholder
SUDO=placeholder
RDP_PASSWORD=placeholder
`

func EnsurePasswordFile(dir string, feedback io.Writer) error {
	path := filepath.Join(dir, "password.txt")
	fmt.Fprintln(feedback, "[*] Проверяем файл паролей:", path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		fmt.Fprintln(feedback, "[*] Файл паролей уже существует. Создание шаблона пропущено.")
		return nil
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, platform.CRLF(passwordTemplate))
	err = errors.Join(err, f.Close())
	if err == nil {
		fmt.Fprintln(feedback, "[OK] Шаблон файла паролей создан. Заполните нужные пароли в password.txt.")
	}
	return err
}
