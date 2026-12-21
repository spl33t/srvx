package tailscale

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const reportLimit = 256

// WaitingFile leaves the source in place until the caller has saved the report.
func WaitingFile(name string) ([]byte, func(), error) {
	file, remove, err := openWaitingFile(name)
	if err != nil || file == nil {
		return nil, nil, err
	}
	defer file.Close()
	data, err := readReport(file)
	if err != nil {
		return nil, nil, err
	}
	return data, remove, nil
}

func readReport(file io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, reportLimit+1))
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать отчёт Taildrop")
	}
	if len(data) > reportLimit {
		return nil, fmt.Errorf("размер отчёта Taildrop превышает %d байт", reportLimit)
	}
	return data, nil
}

func Send(ctx context.Context, target string, files []string) error {
	exe, err := Program()
	if err != nil {
		return err
	}
	if strings.Contains(target, ":") {
		target = "[" + target + "]"
	}
	for _, path := range files {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, exe, "file", "cp", "--name="+filepath.Base(path), "-", target+":")
		cmd.Stdin = file
		err = cmd.Run()
		_ = file.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
