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

	"github.com/spl33t/srvx/srvx-go/internal/targets"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

// The portable release doesn't require CMake. Native packaging uses the exact
// same binaries in the installers and in the archives consumed by srvx update.
func release(tag string, installers bool) error {
	systems := targets.Systems()
	if installers {
		systems = []string{runtime.GOOS}
	}
	var files []string
	for _, system := range systems {
		for _, arch := range targets.Architectures() {
			target, err := targets.For(system, arch)
			if err != nil {
				return err
			}
			if err := build(target, tag); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "[*] Создаём архив %s/%s...\n", system, arch)
			name, err := pack(target)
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
	installers := targets.Installers(system)
	if len(installers) == 0 {
		return nil, fmt.Errorf("CPack: сборка для %s не поддерживается", system)
	}

	cmake, cpack, err := cmakeTools()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, installer := range installers {
		arch, base := installer.Arch, installer.Base
		dir := filepath.Join("dist", "cpack", system+"-"+arch)
		configure := exec.Command(cmake, "-S", "packaging", "-B", dir,
			"-DSRVX_ARCH="+arch, "-DCPACK_PACKAGE_VERSION="+packageVersion(system, tag), "-DCPACK_PACKAGE_FILE_NAME="+base)
		if err := runTool("Настройка CPack для "+base, configure); err != nil {
			return nil, err
		}
		create := exec.Command(cpack, "--config", filepath.Join(dir, "CPackConfig.cmake"), "-B", "dist")
		if err := runTool("Создание установщиков "+base, create); err != nil {
			return nil, err
		}
		for _, suffix := range installer.Suffixes {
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
	return findCMake()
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
