package project

import (
	"errors"
	"fmt"
	"io"
	"os"
)

type keyFile struct {
	path string
	data []byte
	err  error
}

// SSHKey returns the key file loaded with the project. It never reads from disk.
// SSH parsing, agent access and passphrase prompts belong to the SSH client.
func (cfg Config) SSHKey() ([]byte, error) {
	if cfg.Key == "" {
		return nil, os.ErrNotExist
	}
	if cfg.key == nil || cfg.key.path != cfg.Key {
		return nil, errors.New("SSH-ключ не загружен вместе с проектом")
	}
	return cfg.key.data, cfg.key.err
}

func readSSHKey(path string, feedback io.Writer) *keyFile {
	key := &keyFile{path: path}
	if path == "" {
		key.err = os.ErrNotExist
		fmt.Fprintln(feedback, "[*] SSH-ключ не указан. Вход по ключу недоступен.")
		return key
	}
	fmt.Fprintln(feedback, "[*] Читаем SSH-ключ...")
	fmt.Fprintln(feedback, "    Путь:", path)
	key.data, key.err = os.ReadFile(path)
	switch {
	case errors.Is(key.err, os.ErrNotExist):
		fmt.Fprintln(feedback, "[!] SSH-ключ, указанный в конфиге, не найден. Вход по ключу недоступен.")
	case errors.Is(key.err, os.ErrPermission):
		fmt.Fprintln(feedback, "[!] Нет прав на чтение SSH-ключа, указанного в конфиге. Вход по ключу недоступен.")
	case key.err != nil:
		fmt.Fprintf(feedback, "[!] Не удалось прочитать SSH-ключ: %v\n", key.err)
	case len(key.data) == 0:
		key.err = errors.New("файл SSH-ключа пуст")
		fmt.Fprintln(feedback, "[!] Файл SSH-ключа пуст. Вход по ключу недоступен.")
	default:
		fmt.Fprintln(feedback, "[OK] Файл SSH-ключа прочитан.")
	}
	return key
}
