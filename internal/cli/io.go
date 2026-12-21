package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/terminal"
	"golang.org/x/term"
)

type IO struct {
	In               *os.File
	Input            *bufio.Reader
	Out, Err         io.Writer
	feedbackMu       sync.Mutex
	actionCtx        context.Context
	paused           int
	sequence, active uint64
	status           string
}

func New(in *os.File, out, errs io.Writer) *IO {
	if errs == nil {
		errs = os.Stderr
	}
	if _, console := errs.(*os.File); !console {
		errs = &lockedWriter{writer: errs}
	}
	return &IO{In: in, Input: bufio.NewReader(in), Out: out, Err: errs}
}

type lockedWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *lockedWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(data)
}

// PauseFeedback prevents waiting messages from interrupting user input.
func (a *IO) PauseFeedback() func() {
	a.feedbackMu.Lock()
	a.paused++
	a.feedbackMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			a.feedbackMu.Lock()
			a.paused--
			a.feedbackMu.Unlock()
		})
	}
}

// SetStatus replaces the generic waiting message for the current action.
func (a *IO) SetStatus(message string) {
	a.feedbackMu.Lock()
	defer a.feedbackMu.Unlock()
	if a.active != 0 {
		a.status = message
	}
}

// Action provides command feedback centrally, including commands added later.
func (a *IO) Action(ctx context.Context, label string, run func() error) error {
	return a.action(ctx, label, 10*time.Second, run)
}

func (a *IO) action(ctx context.Context, label string, interval time.Duration, run func() error) error {
	a.feedbackMu.Lock()
	a.sequence++
	id, previous := a.sequence, a.active
	previousStatus := a.status
	previousCtx := a.actionCtx
	a.actionCtx = ctx
	a.active = id
	a.status = ""
	fmt.Fprintf(a.Err, "[*] %s: запускаем команду...\n", label)
	a.feedbackMu.Unlock()
	stop, done := make(chan struct{}), make(chan struct{})
	started := time.Now()
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.feedbackMu.Lock()
				if a.paused == 0 && a.active == id {
					if a.status != "" {
						fmt.Fprintf(a.Err, "[*] %s\n", a.status)
					} else {
						fmt.Fprintf(a.Err, "[*] %s: выполнение продолжается (%d с)...\n", label, int(time.Since(started)/time.Second))
					}
				}
				a.feedbackMu.Unlock()
			}
		}
	}()
	defer func() {
		close(stop)
		<-done
		a.feedbackMu.Lock()
		a.active = previous
		a.status = previousStatus
		a.actionCtx = previousCtx
		a.feedbackMu.Unlock()
	}()
	err := run()
	// Stop waiting messages before reporting the final result.
	a.feedbackMu.Lock()
	a.active = 0
	if err == nil {
		fmt.Fprintf(a.Err, "[OK] %s: команда завершена.\n", label)
	} else if errors.Is(err, context.Canceled) {
		fmt.Fprintf(a.Err, "[!] %s: действие отменено.\n", label)
	} else {
		fmt.Fprintf(a.Err, "[!] %s: команда завершилась с ошибкой (код %d).\n", label, ExitCode(err))
	}
	a.feedbackMu.Unlock()
	return err
}

type Code int

func (c Code) Error() string { return fmt.Sprintf("код завершения %d", c) }

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var status Code
	if errors.As(err, &status) {
		return int(status)
	}
	var child *exec.ExitError
	if errors.As(err, &child) && child.ExitCode() > 0 {
		return child.ExitCode()
	}
	var remote interface{ ExitCode() int }
	if errors.As(err, &remote) && remote.ExitCode() > 0 {
		return remote.ExitCode()
	}
	if errors.Is(err, context.Canceled) {
		return 130
	}
	return 1
}

func (a *IO) Prompt(label, fallback string) (string, error) {
	return a.prompt(label, fallback, fallback)
}

func (a *IO) Confirm(label string, fallback bool) (bool, error) {
	value, hint := "N", "y/N"
	if fallback {
		value, hint = "Y", "Y/n"
	}
	answer, err := a.prompt(label, value, hint)
	return Yes(answer), err
}

func (a *IO) prompt(label, fallback, hint string) (string, error) {
	resume := a.PauseFeedback()
	defer resume()
	fmt.Fprintf(a.Err, "%s", label)
	if hint != "" {
		fmt.Fprintf(a.Err, " [%s]", hint)
	}
	fmt.Fprint(a.Err, ": ")
	a.feedbackMu.Lock()
	ctx := a.actionCtx
	a.feedbackMu.Unlock()
	var value string
	var err error
	if ctx != nil && ctx.Done() != nil && term.IsTerminal(int(a.In.Fd())) {
		value, err = terminal.ReadLine(ctx, a.In)
	} else {
		value, err = a.Input.ReadString('\n')
	}
	if err != nil && !(err == io.EOF && value != "") {
		return "", err
	}
	if value = strings.TrimSpace(value); value != "" {
		return value, nil
	}
	return fallback, nil
}

func (a *IO) Secret(label string) (string, error) {
	resume := a.PauseFeedback()
	defer resume()
	if !term.IsTerminal(int(a.In.Fd())) {
		return "", errors.New("для ввода пароля нужен терминал")
	}
	fmt.Fprint(a.Err, label+": ")
	data, err := term.ReadPassword(int(a.In.Fd()))
	fmt.Fprintln(a.Err)
	return string(data), err
}

func Yes(value string) bool {
	return slices.Contains([]string{"y", "yes", "д", "да"}, strings.ToLower(strings.TrimSpace(value)))
}

func (a *IO) Execute(ctx context.Context, program string, args ...string) error {
	resume := a.PauseFeedback()
	defer resume()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.In, a.Err, a.Err
	return cmd.Run()
}

// FindProgram performs at most one installation and always checks the result.
func (a *IO) FindProgram(ctx context.Context, name string, find func() (string, error)) (string, error) {
	return a.findProgram(ctx, name, find, a.installer(ctx, name))
}

func (a *IO) findProgram(ctx context.Context, name string, find func() (string, error), install func() error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	fmt.Fprintf(a.Err, "[*] Ищем %s...\n", name)
	program, err := find()
	if err != nil && install != nil {
		fmt.Fprintf(a.Err, "[!] %s не найден. Можно установить его сейчас.\n", name)
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := install(); err != nil {
			return "", err
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fmt.Fprintf(a.Err, "[*] Повторно ищем %s после установки...\n", name)
		program, err = find()
	}
	if err != nil {
		return "", fmt.Errorf("установите %s и проверьте PATH: %w", name, err)
	}
	fmt.Fprintf(a.Err, "[OK] Найден %s (%s).\n", name, program)
	return program, nil
}
