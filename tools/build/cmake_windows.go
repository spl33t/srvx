package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func findCMake() (string, string, error) {
	fmt.Fprintln(os.Stderr, "[*] CMake или CPack нет в PATH. Ищем их в Visual Studio...")
	vswhere := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft Visual Studio", "Installer", "vswhere.exe")
	out, err := exec.Command(vswhere, "-latest", "-products", "*", "-utf8", "-find",
		`Common7\IDE\CommonExtensions\Microsoft\CMake\CMake\bin\cmake.exe`).Output()
	if err == nil && len(out) > 0 {
		cmake := strings.TrimSpace(string(out))
		return cmake, filepath.Join(filepath.Dir(cmake), "cpack.exe"), nil
	}
	return "", "", fmt.Errorf("для сборки установщика добавьте CMake и CPack в PATH")
}
