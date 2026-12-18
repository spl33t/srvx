// Package childprocess runs a local command for the lifetime of an operation.
// It owns the entire process tree, independently of any particular srvx command.
package childprocess

import (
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
)

type Options struct {
	Args           []string
	Dir            string   // Empty inherits the caller's working directory.
	Env            []string // Nil inherits the caller's environment.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Feedback       io.Writer
	GracePeriod    time.Duration // Zero uses three seconds.
}

// Split separates the optional local command after the first --. Its arguments
// are kept literally, including any subsequent -- or srvx flag names.
func Split(args []string) (options, command []string, err error) {
	index := slices.Index(args, "--")
	if index < 0 {
		return args, nil, nil
	}
	if index+1 == len(args) || strings.TrimSpace(args[index+1]) == "" {
		return nil, nil, errors.New("после -- требуется дочерняя команда")
	}
	return args[:index], args[index+1:], nil
}

// Run starts the child, then runs operation with a shared cancellable context.
// A child exit cancels operation. An operation exit or parent cancellation stops
// the process tree. operation must return when its context is cancelled.
// A nonzero child exit retains its original exit code through errors.Unwrap.
// stdin is closed unless Options.Stdin is provided explicitly.
func Run(ctx context.Context, options Options, operation func(context.Context) error) (result error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(options.Args) == 0 || strings.TrimSpace(options.Args[0]) == "" || operation == nil {
		return errors.New("требуются дочерняя команда и связанная операция")
	}
	if options.GracePeriod < 0 {
		return errors.New("время остановки дочерней команды не может быть отрицательным")
	}
	if options.GracePeriod == 0 {
		options.GracePeriod = 3 * time.Second
	}
	if options.Feedback == nil {
		options.Feedback = io.Discard
	}
	if options.Stdout == nil {
		options.Stdout = os.Stdout
	}
	if options.Stderr == nil {
		options.Stderr = os.Stderr
	}
	// Non-file writers may be shared by stdout, stderr and status messages.
	var outputMu sync.Mutex
	wrap := func(w io.Writer) io.Writer {
		if _, ok := w.(*os.File); ok {
			return w
		}
		return outputWriter{mu: &outputMu, writer: w}
	}
	feedback := wrap(options.Feedback)
	cmd, err := command(options.Args)
	if err != nil {
		return fmt.Errorf("подготовить дочернюю команду: %w", err)
	}
	cmd.Dir, cmd.Env, cmd.Stdin = options.Dir, options.Env, options.Stdin
	cmd.Stdout, cmd.Stderr = wrap(options.Stdout), wrap(options.Stderr)
	cmd.WaitDelay = time.Second
	tree, err := prepareTree(cmd)
	if err != nil {
		return fmt.Errorf("подготовить управление дочерними процессами: %w", err)
	}
	defer func() { result = errors.Join(result, tree.close()) }()
	fmt.Fprintln(feedback, "[*] Запускаем дочернюю команду...")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("запустить дочернюю команду: %w", err)
	}
	if err := tree.started(cmd.Process); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("подключить управление дочерними процессами: %w", err)
	}
	fmt.Fprintln(feedback, "[OK] Дочерняя команда запущена.")
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	childDone := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState.Success() {
			// A descendant may keep a pipe open after the command exits. Its
			// cleanup must not replace the command's successful exit code.
			fmt.Fprintln(feedback, "[*] Дочерняя команда завершилась, но её процессы удерживают вывод. Закрываем оставшиеся процессы.")
			err = nil
		}
		childDone <- err
	}()
	operationDone := make(chan error, 1)
	go func() { operationDone <- operation(ctx) }()
	stop := func() error {
		fmt.Fprintln(feedback, "[*] Останавливаем дочернюю команду и её процессы...")
		if err := tree.interrupt(); err != nil {
			fmt.Fprintln(feedback, "[!] Мягкая остановка недоступна. Завершаем дерево процессов принудительно.")
			if err := tree.kill(); err != nil {
				_ = cmd.Process.Kill()
			}
		}
		timer := time.NewTimer(options.GracePeriod)
		defer timer.Stop()
		select {
		case <-childDone:
		case <-timer.C:
			fmt.Fprintln(feedback, "[!] Дочерняя команда не остановилась вовремя. Завершаем дерево процессов принудительно.")
			killErr := tree.kill()
			if killErr != nil {
				_ = cmd.Process.Kill()
			}
			<-childDone
			if killErr != nil {
				return fmt.Errorf("остановить дерево дочерних процессов: %w", killErr)
			}
		}
		if err := tree.kill(); err != nil {
			return fmt.Errorf("остановить оставшиеся дочерние процессы: %w", err)
		}
		fmt.Fprintln(feedback, "[OK] Дочерняя команда остановлена.")
		return nil
	}
	select {
	case childErr := <-childDone:
		cancel()
		cleanupErr := tree.kill()
		operationErr := <-operationDone
		if parent.Err() != nil {
			return errors.Join(parent.Err(), cleanupErr)
		}
		if childErr != nil {
			fmt.Fprintln(feedback, "[!] Дочерняя команда завершилась с ошибкой.")
			return errors.Join(fmt.Errorf("дочерняя команда: %w", childErr), cleanupErr)
		}
		fmt.Fprintln(feedback, "[OK] Дочерняя команда завершена.")
		if errors.Is(operationErr, context.Canceled) {
			operationErr = nil
		}
		return errors.Join(operationErr, cleanupErr, parent.Err())
	case operationErr := <-operationDone:
		cancel()
		return errors.Join(operationErr, parent.Err(), stop())
	case <-ctx.Done():
		cancel()
		cleanupErr := stop()
		<-operationDone
		return errors.Join(ctx.Err(), cleanupErr)
	}
}

type outputWriter struct {
	mu     *sync.Mutex
	writer io.Writer
}

func (w outputWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(data)
}
