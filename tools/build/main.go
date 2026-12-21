// Command build discovers command handlers and builds or tests srvx.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/targets"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

func main() {
	mode := "build"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if err := dispatch(mode); err != nil {
		fmt.Fprintln(os.Stderr, "[!]", err)
		os.Exit(1)
	}
}

func dispatch(mode string) error {
	if !exists("go.mod") || !exists("commands") {
		return fmt.Errorf("run the build tool from the repository root")
	}
	if err := generateRegistry(); err != nil {
		return err
	}
	if mode == "generate" {
		return nil
	}
	if mode == "test" {
		cmd := goCommand(runtime.GOOS, runtime.GOARCH, "test", "./...")
		cmd.Stdout = os.Stdout
		return runTool("Тесты Go", cmd)
	}
	tag, err := releaseTag()
	if err != nil {
		return err
	}
	switch mode {
	case "build":
		target, err := targets.For(runtime.GOOS, runtime.GOARCH)
		if err != nil {
			return err
		}
		return build(target, tag)
	case "release", "package":
		return release(tag, mode == "package")
	default:
		return fmt.Errorf("usage: go run ./tools/build [generate|build|test|release|package]")
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func goCommand(osName, arch string, args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+osName, "GOARCH="+arch)
	cmd.Stdin = os.Stdin
	return cmd
}

func runTool(label string, cmd *exec.Cmd) error {
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stderr
	}
	cmd.Stderr = os.Stderr
	return cli.New(os.Stdin, os.Stdout, os.Stderr).Action(context.Background(), label, cmd.Run)
}

func gitOutput(args ...string) string {
	data, err := exec.Command("git", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func releaseTag() (string, error) {
	tag := os.Getenv("SRVX_VERSION")
	if tag != "" && !version.Valid(tag) {
		return "", fmt.Errorf("SRVX_VERSION must be a complete version such as v1.2.3")
	}
	if tag == "" {
		tag = gitOutput("describe", "--tags", "--exact-match")
		if !version.Valid(tag) || gitOutput("status", "--porcelain") != "" {
			tag = "dev"
		}
	}
	return tag, nil
}

func build(target targets.Target, tag string) error {
	commit := gitOutput("rev-parse", "--short=12", "HEAD")
	if commit == "" {
		commit = "unknown"
	}
	builtAt := time.Now().UTC().Format(time.RFC3339)
	flags := []string{
		"-X=" + version.Module + "/internal/version.Value=" + tag,
		"-X=" + version.Module + "/internal/version.Commit=" + commit,
		"-X=" + version.Module + "/internal/version.BuiltAt=" + builtAt,
		"-X=" + version.Module + "/internal/version.Stamp=" + version.StampValue(tag, commit, builtAt),
	}
	path := filepath.Join("dist", target.Directory(), target.Binary)
	cmd := goCommand(target.OS, target.Arch, "build", "-trimpath", "-ldflags", strings.Join(flags, " "), "-o", path, ".")
	return runTool(fmt.Sprintf("Сборка %s (%s)", path, tag), cmd)
}

func pack(target targets.Target) (string, error) {
	name := target.Archive()
	files := []struct{ path, name string }{
		{filepath.Join("dist", target.Directory(), target.Binary), target.Binary},
		{"README.md", "README.md"},
	}
	var buf bytes.Buffer
	if target.Format == targets.ZIP {
		z := zip.NewWriter(&buf)
		for _, file := range files {
			data, err := os.ReadFile(file.path)
			if err != nil {
				return "", err
			}
			w, err := z.Create(file.name)
			if err != nil {
				return "", err
			}
			if _, err := w.Write(data); err != nil {
				return "", err
			}
		}
		if err := z.Close(); err != nil {
			return "", err
		}
	} else {
		gz := gzip.NewWriter(&buf)
		t := tar.NewWriter(gz)
		for _, file := range files {
			data, err := os.ReadFile(file.path)
			if err != nil {
				return "", err
			}
			mode := int64(0644)
			if file.name == target.Binary {
				mode = 0755
			}
			if err := t.WriteHeader(&tar.Header{Name: file.name, Size: int64(len(data)), Mode: mode}); err != nil {
				return "", err
			}
			if _, err := t.Write(data); err != nil {
				return "", err
			}
		}
		if err := t.Close(); err != nil {
			return "", err
		}
		if err := gz.Close(); err != nil {
			return "", err
		}
	}
	return name, os.WriteFile(filepath.Join("dist", name), buf.Bytes(), 0644)
}
