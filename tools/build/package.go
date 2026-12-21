package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/version"
)

// The portable release doesn't require CMake. Native packaging uses the exact
// same binaries in the installers and in the archives consumed by srvx update.
func release(tag string, installers bool) error {
	systems := []string{"windows", "darwin", "linux"}
	if installers {
		systems = []string{runtime.GOOS}
	}
	var files []string
	for _, system := range systems {
		for _, arch := range []string{"amd64", "arm64"} {
			if err := build(system, arch, tag); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "[*] Создаём архив %s/%s...\n", system, arch)
			name, err := pack(system, arch)
			if err != nil {
				return err
			}
			files = append(files, name)
		}
	}
	if installers {
		packages, err := nativePackages(tag)
		if err != nil {
			return err
		}
		files = append(files, packages...)
	}
	fmt.Fprintln(os.Stderr, "[*] Вычисляем SHA-256 для файлов релиза...")
	if err := checksums("dist", files); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[OK] В dist собрано файлов: %d. Контрольные суммы записаны в SHA256SUMS.\n", len(files))
	return nil
}

// releaseTag validates the tag before it reaches CMake. Package managers
// have their own version syntax; the executable keeps its original tag.
func packageVersion(system, tag string) string {
	v := version.PackageVersion(tag)
	core, pre, ok := strings.Cut(v, "-")
	if system == "darwin" {
		return core
	}
	if system == "linux" && ok {
		// In both dpkg and rpm a tilde orders prereleases before the final.
		return core + "~" + strings.ReplaceAll(pre, "-", ".")
	}
	return v
}

func nativePackages(tag string) ([]string, error) {
	system := runtime.GOOS
	arches := []string{"amd64", "arm64"}
	var suffixes []string
	switch system {
	case "windows":
		suffixes = []string{".exe"}
	case "linux":
		suffixes = []string{".deb", ".rpm"}
	case "darwin":
		arches = []string{"universal"}
		suffixes = []string{".pkg"}
	default:
		return nil, fmt.Errorf("CPack: сборка для %s не поддерживается", system)
	}

	cmake, cpack, err := cmakeTools()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, arch := range arches {
		dir := filepath.Join("dist", "cpack", system+"-"+arch)
		base := "srvx-" + system + "-" + arch
		if system == "windows" {
			base += "-setup"
		}
		configure := exec.Command(cmake, "-S", "packaging", "-B", dir,
			"-DSRVX_ARCH="+arch, "-DCPACK_PACKAGE_VERSION="+packageVersion(system, tag), "-DCPACK_PACKAGE_FILE_NAME="+base)
		if err := runTool("Настройка CPack для "+base, configure); err != nil {
			return nil, err
		}
		create := exec.Command(cpack, "--config", filepath.Join(dir, "CPackConfig.cmake"), "-B", "dist")
		if err := runTool("Создание установщиков "+base, create); err != nil {
			return nil, err
		}
		for _, suffix := range suffixes {
			files = append(files, base+suffix)
		}
	}
	return files, nil
}

func cmakeTools() (string, string, error) {
	cmake, cmakeErr := exec.LookPath("cmake")
	cpack, cpackErr := exec.LookPath("cpack")
	if cmakeErr == nil && cpackErr == nil {
		return cmake, cpack, nil
	}
	if runtime.GOOS == "windows" {
		fmt.Fprintln(os.Stderr, "[*] CMake или CPack нет в PATH. Ищем их в Visual Studio...")
		vswhere := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft Visual Studio", "Installer", "vswhere.exe")
		out, err := exec.Command(vswhere, "-latest", "-products", "*", "-utf8", "-find",
			`Common7\IDE\CommonExtensions\Microsoft\CMake\CMake\bin\cmake.exe`).Output()
		if err == nil && len(out) > 0 {
			cmake = strings.TrimSpace(string(out))
			return cmake, filepath.Join(filepath.Dir(cmake), "cpack.exe"), nil
		}
	}
	return "", "", fmt.Errorf("для сборки установщика добавьте CMake и CPack в PATH")
}

func checksums(dir string, names []string) error {
	var sums strings.Builder
	for _, name := range names {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, err := io.Copy(hash, f)
		f.Close()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("пустой файл релиза: %s", name)
		}
		fmt.Fprintf(&sums, "%x  %s\n", hash.Sum(nil), name)
	}
	return os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums.String()), 0644)
}
