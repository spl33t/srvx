// Command build discovers command handlers and builds or tests srvx.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/version"
)

func main() {
	mode := "build"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if err := dispatch(mode); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func dispatch(mode string) error {
	if !exists("go.mod") || !exists("commands/contracts.go") {
		return fmt.Errorf("run the build tool from the repository root")
	}
	if err := generateRegistry(); err != nil {
		return err
	}
	switch mode {
	case "test":
		return goCommand(runtime.GOOS, runtime.GOARCH, "test", "./...")
	case "build":
		return build(runtime.GOOS, runtime.GOARCH)
	case "release":
		if err := os.MkdirAll("dist", 0755); err != nil {
			return err
		}
		var sums strings.Builder
		for _, osName := range []string{"windows", "darwin", "linux"} {
			for _, arch := range []string{"amd64", "arm64"} {
				if err := build(osName, arch); err != nil {
					return err
				}
				name, err := pack(osName, arch)
				if err != nil {
					return err
				}
				data, err := os.ReadFile(filepath.Join("dist", name))
				if err != nil {
					return err
				}
				fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
			}
		}
		return os.WriteFile("dist/SHA256SUMS", []byte(sums.String()), 0644)
	default:
		return fmt.Errorf("usage: go run ./tools/build [build|test|release]")
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func goCommand(osName, arch string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+osName, "GOARCH="+arch)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	return cmd.Run()
}

func binary(osName string) string {
	if osName == "windows" {
		return "srvx.exe"
	}
	return "srvx"
}

func build(osName, arch string) error {
	tag := os.Getenv("SRVX_VERSION")
	if tag != "" && !version.Valid(tag) {
		return fmt.Errorf("SRVX_VERSION must be a complete version such as v1.2.3")
	}
	gitOutput := func(args ...string) string {
		data, err := exec.Command("git", args...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(data))
	}
	commit := gitOutput("rev-parse", "--short=12", "HEAD")
	if commit == "" {
		commit = "unknown"
	}
	if tag == "" {
		tag = gitOutput("describe", "--tags", "--exact-match")
		if !version.Valid(tag) || gitOutput("status", "--porcelain") != "" {
			tag = "dev"
		}
	}
	builtAt := time.Now().UTC().Format(time.RFC3339)
	flags := []string{
		"-X=" + version.Module + "/internal/version.Value=" + tag,
		"-X=" + version.Module + "/internal/version.Commit=" + commit,
		"-X=" + version.Module + "/internal/version.BuiltAt=" + builtAt,
		"-X=" + version.Module + "/internal/version.Stamp=" + version.StampValue(tag, commit, builtAt),
	}
	path := filepath.Join("dist", osName+"-"+arch, binary(osName))
	fmt.Println("Building", path)
	return goCommand(osName, arch, "build", "-trimpath", "-ldflags", strings.Join(flags, " "), "-o", path, ".")
}

func pack(osName, arch string) (string, error) {
	base := "srvx-" + osName + "-" + arch
	files := []struct{ path, name string }{
		{filepath.Join("dist", osName+"-"+arch, binary(osName)), binary(osName)},
		{"README.md", "README.md"},
	}
	var buf bytes.Buffer
	var name string
	if osName == "windows" {
		name = base + ".zip"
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
		name = base + ".tar.gz"
		gz := gzip.NewWriter(&buf)
		t := tar.NewWriter(gz)
		for _, file := range files {
			data, err := os.ReadFile(file.path)
			if err != nil {
				return "", err
			}
			mode := int64(0644)
			if file.name == binary(osName) {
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
