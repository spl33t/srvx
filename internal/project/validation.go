package project

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
)

var configValidator = func() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterAlias("srvx_host", "required,hostname_rfc1123|ip")
	v.RegisterAlias("srvx_port", "min=1,max=65535")
	_ = v.RegisterValidation("srvx_login", func(f validator.FieldLevel) bool { return ValidLogin(f.Field().String()) })
	v.RegisterTagNameFunc(func(f reflect.StructField) string { return strings.Split(f.Tag.Get("toml"), ",")[0] })
	return v
}()

func ValidHost(value string) bool {
	return configValidator.Var(value, "srvx_host") == nil
}

func ValidLogin(value string) bool {
	return value != "" && !strings.ContainsAny(value, "\r\n\x00\"%!^&|<>") && !strings.HasPrefix(value, "-")
}

var sshSetupUser = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func ValidSSHSetupUser(user string) bool { return sshSetupUser.MatchString(user) }

func ParseServer(value string) (string, error) {
	server := strings.Trim(strings.TrimSpace(value), "[]")
	if !ValidHost(server) {
		return "", errors.New("server: укажите корректный IP или hostname сервера")
	}
	return server, nil
}

// ParsePort uses the same validation alias as Config.Port.
func ParsePort(value string) (int, error) {
	port, err := strconv.Atoi(cmp.Or(value, strconv.Itoa(DefaultPort)))
	if err != nil || configValidator.Var(port, "srvx_port") != nil {
		return 0, errors.New("port: ожидается число от 1 до 65535")
	}
	return port, nil
}

// RequireSSH checks the additional requirements of SSH-based actions.
func RequireSSH(cfg Config) error {
	if _, err := ParseServer(cfg.Server); err != nil {
		return err
	}
	if !ValidLogin(cfg.User) {
		return fmt.Errorf("для SSH укажите допустимый user в %s", Filename)
	}
	_, err := ParsePort(strconv.Itoa(cfg.SSHPort()))
	return err
}

func (cfg Config) SSHPort() int { return cmp.Or(cfg.Port, DefaultPort) }

// Validation messages name fields and rules, never their values.
func validationError(err error) error {
	if err == nil {
		return nil
	}
	var failures validator.ValidationErrors
	if !errors.As(err, &failures) || len(failures) == 0 {
		return errors.New("не удалось проверить конфигурацию проекта")
	}
	f := failures[0]
	message := "некорректное значение"
	switch f.Tag() {
	case "required", "required_if":
		message = "обязательное поле"
	case "oneof":
		message = "допустимые значения: " + f.Param()
	case "srvx_port":
		message = "ожидается число от 1 до 65535"
	case "gte":
		message = "значение должно быть не меньше " + f.Param()
	case "srvx_login":
		message = "некорректное имя пользователя"
	}
	return fmt.Errorf("%s: %s", f.Field(), message)
}
