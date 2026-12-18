package sshcmd

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

type contextKey struct{}

// Settings configures one invocation. The default checks OpenSSH known_hosts
// and records previously unknown hosts, as the old accept-new probes did.
type Settings struct {
	Terminal        *cli.IO
	KnownHostsFile  string
	HostKeyCallback ssh.HostKeyCallback
	Secret          func(string) (string, error)
}

func WithSettings(ctx context.Context, settings Settings) context.Context {
	return context.WithValue(ctx, contextKey{}, settings)
}
func WithTerminal(ctx context.Context, console *cli.IO) context.Context {
	settings, _ := ctx.Value(contextKey{}).(Settings)
	settings.Terminal = console
	return WithSettings(ctx, settings)
}
func settingsFor(ctx context.Context) Settings {
	settings, _ := ctx.Value(contextKey{}).(Settings)
	if settings.Terminal == nil {
		settings.Terminal = cli.New(os.Stdin, os.Stdout, os.Stderr)
	}
	if settings.Secret == nil {
		settings.Secret = settings.Terminal.Secret
	}
	return settings
}

// ConnectError is a failure before an authenticated session is available.
type ConnectError struct{ Err error }

func (e *ConnectError) Error() string { return "SSH: " + e.Err.Error() }
func (e *ConnectError) Unwrap() error { return e.Err }
func (e *ConnectError) ExitCode() int { return 255 }

type RemoteError struct{ Err *ssh.ExitError }

func (e *RemoteError) Error() string { return e.Err.Error() }
func (e *RemoteError) Unwrap() error { return e.Err }
func (e *RemoteError) ExitCode() int { return e.Err.ExitStatus() }

func Result(err error) error {
	var exit *ssh.ExitError
	if errors.As(err, &exit) {
		return &RemoteError{Err: exit}
	}
	return err
}

type Client struct {
	ssh       *ssh.Client
	done      chan struct{}
	once      sync.Once
	filesOnce sync.Once
	filesMu   sync.Mutex
	files     *sftp.Client
	filesErr  error
	report    func(string, ...any)
}

func (c *Client) Close() error {
	var err error
	c.once.Do(func() {
		c.report("[*] Закрываем SSH-соединение...")
		close(c.done)
		err = c.ssh.Close()
		c.filesMu.Lock()
		files := c.files
		c.filesMu.Unlock()
		if files != nil {
			_ = files.Close()
		}
		if err == nil {
			c.report("[OK] SSH-соединение закрыто.")
		} else {
			c.report("[!] Не удалось корректно закрыть SSH-соединение: %v", err)
		}
	})
	return err
}
func (c *Client) fileClient() (*sftp.Client, error) {
	c.filesOnce.Do(func() {
		c.report("[*] Открываем передачу файлов по SFTP...")
		files, err := sftp.NewClient(c.ssh)
		c.filesMu.Lock()
		c.files, c.filesErr = files, err
		c.filesMu.Unlock()
		if err == nil {
			c.report("[OK] SFTP-соединение готово.")
		}
	})
	return c.files, c.filesErr
}
func (c *Client) NewSession() (*ssh.Session, error) {
	c.report("[*] Открываем сеанс на SSH-сервере...")
	session, err := c.ssh.NewSession()
	if err == nil {
		c.report("[OK] SSH-сеанс открыт.")
	}
	return session, err
}
func connect(ctx context.Context, cfg project.Config, passwords project.Passwords, interactive, keyOnly bool) (*Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := project.RequireSSH(cfg); err != nil {
		return nil, err
	}
	settings := settingsFor(ctx)
	report := func(format string, args ...any) {
		fmt.Fprintf(settings.Terminal.Err, format+"\n", args...)
	}
	readSecret := func(label string) (string, error) {
		resume := settings.Terminal.PauseFeedback()
		defer resume()
		return settings.Secret(label)
	}
	port := cfg.SSHPort()
	address := net.JoinHostPort(cfg.Server, strconv.Itoa(port))
	report("[*] Подключаемся по SSH к %s@%s...", cfg.User, address)
	lastAuth := ""
	keyMethod := func(signers ...ssh.Signer) ssh.AuthMethod {
		return ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			report("[*] Пробуем SSH-ключ...")
			lastAuth = "ключу"
			return signers, nil
		})
	}
	var methods []ssh.AuthMethod
	var keyErr error
	if cfg.Key != "" {
		data, err := cfg.SSHKey()
		if err == nil {
			report("[*] Готовим загруженный SSH-ключ к авторизации...")
			signer, err := ssh.ParsePrivateKey(data)
			if err != nil {
				var encrypted *ssh.PassphraseMissingError
				var public ssh.PublicKey
				if errors.As(err, &encrypted) {
					public = encrypted.PublicKey
				} else {
					public, _, _, _, _ = ssh.ParseAuthorizedKey(data)
				}
				if public != nil {
					report("[*] Проверяем этот ключ в ssh-agent...")
					if signers, closeAgent := agentSigners(public); len(signers) > 0 {
						defer closeAgent()
						methods = append(methods, keyMethod(signers...))
						report("[OK] Ключ доступен через ssh-agent.")
					} else {
						report("[*] Ключ в ssh-agent недоступен. Проверяем возможность входа без агента.")
					}
				}
				if len(methods) == 0 && errors.As(err, &encrypted) && interactive {
					report("[*] SSH-ключ зашифрован. Нужна парольная фраза.")
					phrase, promptErr := readSecret("Парольная фраза SSH-ключа")
					if promptErr == nil {
						signer, err = ssh.ParsePrivateKeyWithPassphrase(data, []byte(phrase))
					} else {
						err = promptErr
					}
				}
			}
			if err == nil {
				methods = append(methods, keyMethod(signer))
				report("[OK] SSH-ключ готов к авторизации.")
			} else {
				keyErr = err
				if len(methods) == 0 {
					report("[!] Не удалось использовать SSH-ключ: %v", err)
				}
			}
		} else {
			if !errors.Is(err, os.ErrNotExist) {
				keyErr = err
			}
			report("[*] Вход по SSH-ключу пропущен: %v", err)
		}
	} else {
		report("[*] SSH-ключ не указан. Вход по ключу пропущен.")
	}
	if keyOnly {
		report("[*] Проверяем только вход по ключу; вход по паролю в этой проверке не выполняется.")
	} else if passwords.SSH == "" {
		report("[*] Сохранённый SSH-пароль не задан.")
		if interactive {
			report("[*] При необходимости потребуется ручной ввод SSH-пароля.")
		} else {
			report("[*] Вход по паролю пропущен: автоматическая проверка не запрашивает пароль вручную.")
		}
	}
	if !keyOnly && (passwords.SSH != "" || interactive) {
		calls := 0
		method := ssh.PasswordCallback(func() (string, error) {
			calls++
			lastAuth = "паролю"
			if calls > 1 {
				report("[!] SSH-пароль не принят сервером.")
			}
			if calls == 1 && passwords.SSH != "" {
				report("[*] Пробуем SSH-пароль из файла паролей...")
				return passwords.SSH, nil
			}
			if !interactive {
				return "", ErrNoCredentials
			}
			report("[*] Переходим к ручному вводу SSH-пароля.")
			return readSecret("Пароль SSH для " + cfg.User + "@" + cfg.Server)
		})
		attempts := 1
		if interactive {
			attempts = 2
		}
		methods = append(methods, ssh.RetryableAuthMethod(method, attempts))
	}
	if len(methods) == 0 {
		report("[!] Для SSH нет доступных способов автоматического входа.")
		if keyErr != nil {
			return nil, &ConnectError{Err: fmt.Errorf("SSH-ключ: %w", keyErr)}
		}
		return nil, ErrNoCredentials
	}
	callback := settings.HostKeyCallback
	if callback == nil {
		name := settings.KnownHostsFile
		if name == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			name = filepath.Join(home, ".ssh", "known_hosts")
		}
		report("[*] Проверяем ключ сервера по known_hosts: %s", name)
		callback = hostVerifier(name, settings.Terminal.Err)
	}
	verifyHost := callback
	var hostReported sync.Once
	callback = func(host string, remote net.Addr, key ssh.PublicKey) error {
		err := verifyHost(host, remote, key)
		hostReported.Do(func() {
			if err == nil {
				report("[OK] Ключ SSH-сервера проверен.")
			} else {
				report("[!] Проверка ключа SSH-сервера не пройдена: %v", err)
			}
		})
		return err
	}
	report("[*] Устанавливаем сетевое соединение с SSH-сервером...")
	raw, err := (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		report("[!] Не удалось подключиться к SSH-серверу: %v", err)
		return nil, &ConnectError{Err: err}
	}
	report("[OK] Сетевое соединение установлено.")
	report("[*] Ожидаем защищённое SSH-соединение и авторизацию...")
	handshakeTimeout := 30 * time.Second
	if interactive {
		handshakeTimeout = 2 * time.Minute
	}
	_ = raw.SetDeadline(time.Now().Add(handshakeTimeout))
	cancelHandshake := context.AfterFunc(ctx, func() { _ = raw.Close() })
	reportedFailures := 0
	conn, chans, reqs, err := ssh.NewClientConn(raw, address, &ssh.ClientConfig{
		User: cfg.User, Auth: methods, HostKeyCallback: callback,
		AuthCallback: func(auth *ssh.ClientAuthContext) (ssh.AuthMethod, error) {
			for _, method := range auth.TriedMethods[reportedFailures:] {
				switch method {
				case "publickey":
					report("[!] Вход по SSH-ключу не удался.")
				case "password":
					report("[!] Вход по SSH-паролю не удался.")
				}
			}
			reportedFailures = len(auth.TriedMethods)
			return nil, nil
		},
		BannerCallback: func(message string) error {
			fmt.Fprint(settings.Terminal.Err, message)
			if message != "" && message[len(message)-1] != '\n' {
				fmt.Fprintln(settings.Terminal.Err)
			}
			return nil
		},
	})
	cancelHandshake()
	if err != nil {
		_ = raw.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		report("[!] SSH-подключение не установлено.")
		return nil, &ConnectError{Err: err}
	}
	_ = raw.SetDeadline(time.Time{})
	if lastAuth != "" {
		report("[OK] SSH: вход выполнен по %s.", lastAuth)
	} else {
		report("[OK] SSH: соединение установлено.")
	}
	client := &Client{ssh: ssh.NewClient(conn, chans, reqs), done: make(chan struct{}), report: report}
	if cfg.Interval > 0 {
		report("[*] Контроль SSH-соединения включён: интервал %d с, допустимо пропусков %d.", cfg.Interval, cfg.Count)
		go client.keepalive(time.Duration(cfg.Interval)*time.Second, cfg.Count)
	} else {
		report("[*] Контроль SSH-соединения отключён в конфиге.")
	}
	return client, nil
}

func (c *Client) keepalive(interval time.Duration, count int) {
	if count < 1 {
		count = 1
	}
	timer := time.NewTicker(interval)
	defer timer.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-timer.C:
		}
		reply := make(chan error, 1)
		go func() { _, _, err := c.ssh.SendRequest("keepalive@openssh.com", true, nil); reply <- err }()
		select {
		case <-c.done:
			return
		case err := <-reply:
			if err != nil {
				select {
				case <-c.done:
					return
				default:
				}
				c.report("[!] Контроль SSH-соединения обнаружил разрыв: %v", err)
				_ = c.Close()
				return
			}
		case <-time.After(interval * time.Duration(count)):
			select {
			case <-c.done:
				return
			default:
			}
			c.report("[!] SSH-сервер не ответил на проверку соединения за %s.", interval*time.Duration(count))
			_ = c.Close()
			return
		}
	}
}

func hostVerifier(name string, feedback io.Writer) ssh.HostKeyCallback {
	return func(host string, remote net.Addr, key ssh.PublicKey) error {
		check := func() error {
			if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
				return &knownhosts.KeyError{}
			}
			callback, err := knownhosts.New(name)
			if err != nil {
				return err
			}
			return callback(host, remote, key)
		}
		err := check()
		if err == nil {
			return nil
		}
		var unknown *knownhosts.KeyError
		if !errors.As(err, &unknown) || len(unknown.Want) != 0 {
			return fmt.Errorf("ключ сервера %s не совпадает с known_hosts: %w", host, err)
		}
		fmt.Fprintln(feedback, "[*] SSH-сервер ещё не сохранён в known_hosts. Добавляем ключ по политике accept-new...")
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		return platform.WithFileLock(name+".lock", func() error {
			err := check()
			if err == nil {
				return nil
			}
			var unknown *knownhosts.KeyError
			if !errors.As(err, &unknown) || len(unknown.Want) != 0 {
				return err
			}
			file, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			defer file.Close()
			_, err = fmt.Fprintln(file, knownhosts.Line([]string{knownhosts.Normalize(host)}, key))
			if err == nil {
				fmt.Fprintln(feedback, "[OK] Ключ SSH-сервера сохранён в known_hosts.")
			}
			return err
		})
	}
}

func agentSigners(identity ssh.PublicKey) ([]ssh.Signer, func()) {
	conn, err := openAgent()
	if err != nil {
		return nil, func() {}
	}
	timer := time.AfterFunc(3*time.Second, func() { _ = conn.Close() })
	signers, err := agent.NewClient(conn).Signers()
	timer.Stop()
	if err != nil {
		_ = conn.Close()
		return nil, func() {}
	}
	var selected []ssh.Signer
	for _, signer := range signers {
		if equalKey(identity, signer.PublicKey()) {
			selected = append(selected, signer)
		}
	}
	if len(selected) == 0 {
		_ = conn.Close()
	}
	return selected, func() { _ = conn.Close() }
}

// equalKey is also used by tests without depending on key encoding text.
func equalKey(a, b ssh.PublicKey) bool {
	return subtle.ConstantTimeCompare(a.Marshal(), b.Marshal()) == 1
}
