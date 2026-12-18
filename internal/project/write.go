package project

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
)

// Write uses the same schema, normalization and validation as Read.
func Write(cfg Config) error {
	cfg, err := prepare(cfg)
	if err != nil {
		return err
	}
	data, err := toml.Marshal(cfg)
	if err != nil {
		return err
	}
	return platform.AtomicWrite(filepath.Join(cfg.Dir, Filename), data, 0600)
}

// Initialize preserves logins for the same server and creates missing files.
func Initialize(cfg Config, feedback io.Writer) error {
	if feedback == nil {
		feedback = os.Stderr
	}
	cfg = normalize(cfg)
	return WithLock(cfg.Dir, func() error {
		fmt.Fprintln(feedback, "[*] Проверяем прежнюю конфигурацию проекта...")
		old, err := readConfig(cfg.Dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("прочитать прежний %s: %w", Filename, err)
		}
		old = normalize(old)
		if err == nil && strings.EqualFold(old.Server, cfg.Server) && strings.EqualFold(old.ServerOS, cfg.ServerOS) {
			fmt.Fprintln(feedback, "[*] Сервер прежний. Сохраняем настроенные логины.")
			cfg.RDPUser = old.RDPUser
			if cfg.IsWindows() && cfg.User == "" {
				cfg.User = old.User
			}
		} else {
			fmt.Fprintln(feedback, "[*] Создаём конфигурацию с указанными настройками сервера.")
		}
		fmt.Fprintln(feedback, "[*] Проверяем и сохраняем настройки проекта...")
		if err := Write(cfg); err != nil {
			return err
		}
		fmt.Fprintln(feedback, "[OK] Конфигурация проекта сохранена.")
		return EnsurePasswordFile(cfg.Dir, feedback)
	})
}

// WriteUser updates the original settings without persisting resolved paths or
// loaded passwords. Callers hold the project lock while checking server identity.
func WriteUser(cfg Config, user string) error {
	current, err := readConfig(cfg.Dir)
	if err != nil {
		return err
	}
	current.User = user
	return Write(current)
}
