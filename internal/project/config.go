package project

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const Filename = "srvx.toml"
const DefaultPort = 22

// Config is both the TOML schema and the settings passed to commands.
// Dir, Passwords and key are runtime data and are never written to the config file.
type Config struct {
	Server       string    `toml:"server" validate:"srvx_host" comment:"IP или hostname сервера."`
	ServerOS     string    `toml:"server_os" validate:"oneof=linux windows" comment:"ОС сервера: linux или windows."`
	Tailscale    bool      `toml:"tailscale" comment:"Проверять доступность узла в Tailscale."`
	User         string    `toml:"user" validate:"required_if=ServerOS linux,omitempty,srvx_login" comment:"SSH-пользователь. Для Windows можно заполнить после настройки OpenSSH."`
	Port         int       `toml:"port" validate:"srvx_port" comment:"Порт SSH и SFTP."`
	Key          string    `toml:"ssh_key" comment:"Приватный SSH-ключ; относительный путь от srvx.toml."`
	PasswordFile string    `toml:"password_file" comment:"Файл паролей SSH, sudo и RDP; относительный путь от srvx.toml."`
	Interval     int       `toml:"server_alive_interval" validate:"gte=0" comment:"Интервал проверки SSH-соединения в секундах; 0 отключает проверки."`
	Count        int       `toml:"server_alive_count_max" validate:"gte=0" comment:"Допустимое число пропущенных проверок SSH."`
	RDPUser      string    `toml:"rdp_user" validate:"omitempty,srvx_login" comment:"RDP-пользователь. Пустое значение использует SSH-пользователя."`
	Sudo         bool      `toml:"auto_sudo" comment:"Использовать sudo для Linux-команд."`
	LXQtUser     string    `toml:"lxqt_https_user" comment:"Пользователь веб-интерфейса LXQt."`
	Dir          string    `toml:"-" validate:"-"`
	Passwords    Passwords `toml:"-" validate:"-"`
	key          *keyFile  `toml:"-" validate:"-"`
}

func (c Config) IsWindows() bool { return c.ServerOS == "windows" }

// Defaults is the only source of defaults for file loading and init.
func Defaults(dir string) Config {
	return Config{Dir: dir, ServerOS: "linux", Port: DefaultPort, Key: "my_key",
		PasswordFile: "password.txt", Interval: 15, Count: 20, Sudo: true, LXQtUser: "desktop"}
}

// Load reads and validates the local config, saved passwords and SSH key file.
func Load(dir string, feedback io.Writer) (Config, error) {
	if feedback == nil {
		feedback = os.Stderr
	}
	fmt.Fprintln(feedback, "[*] Загружаем конфигурацию проекта...")
	path := filepath.Join(dir, Filename)
	fmt.Fprintln(feedback, "    Путь:", path)
	cfg, err := Read(dir)
	if err != nil {
		return Config{}, fmt.Errorf("загрузить %s: %w", path, err)
	}
	cfg.Passwords, err = readPasswords(cfg.PasswordFile, feedback)
	if err != nil {
		return Config{}, err
	}
	cfg.key = readSSHKey(cfg.Key, feedback)
	fmt.Fprintln(feedback, "[OK] Конфигурация проекта загружена.")
	return cfg, nil
}

// Read validates settings and resolves paths, without loading passwords or keys.
// It is also used for locked updates and background polling.
func Read(dir string) (Config, error) {
	cfg, err := readConfig(dir)
	if err != nil {
		return Config{}, err
	}
	if cfg, err = prepare(cfg); err != nil {
		return Config{}, err
	}
	cfg.Key = projectPath(dir, cfg.Key)
	cfg.PasswordFile = projectPath(dir, cfg.PasswordFile)
	return cfg, nil
}

// readConfig preserves relative paths for updates and distinguishes omitted
// fields from explicit zero/false values by decoding over Defaults.
func readConfig(dir string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(dir, Filename))
	if err != nil {
		return Config{}, err
	}
	cfg := Defaults(dir)
	if err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(&cfg); err != nil {
		// Decoder errors can contain source values. Report keys/positions only.
		var unknown *toml.StrictMissingError
		if errors.As(err, &unknown) && len(unknown.Errors) > 0 {
			return Config{}, fmt.Errorf("%s: неизвестное поле %s", Filename, strings.Join(unknown.Errors[0].Key(), "."))
		}
		var decode *toml.DecodeError
		if errors.As(err, &decode) {
			line, column := decode.Position()
			return Config{}, fmt.Errorf("%s:%d:%d: %s: неверный синтаксис TOML или тип значения", Filename, line, column, strings.Join(decode.Key(), "."))
		}
		return Config{}, fmt.Errorf("%s: неверный формат TOML", Filename)
	}
	return cfg, nil
}

func prepare(cfg Config) (Config, error) {
	cfg = normalize(cfg)
	return cfg, validationError(configValidator.Struct(cfg))
}

func normalize(cfg Config) Config {
	defaults := Defaults(cfg.Dir)
	cfg.Server = strings.Trim(strings.TrimSpace(cfg.Server), "[]")
	cfg.ServerOS = strings.ToLower(cmp.Or(cfg.ServerOS, defaults.ServerOS))
	cfg.Key = cmp.Or(cfg.Key, defaults.Key)
	cfg.PasswordFile = cmp.Or(cfg.PasswordFile, defaults.PasswordFile)
	cfg.LXQtUser = cmp.Or(cfg.LXQtUser, defaults.LXQtUser)
	return cfg
}

func projectPath(dir, value string) string {
	value = filepath.FromSlash(strings.ReplaceAll(value, "\\", "/"))
	if filepath.IsAbs(value) {
		return value
	}
	if strings.HasPrefix(filepath.ToSlash(value), "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, value[2:])
		}
	}
	return filepath.Join(dir, value)
}
