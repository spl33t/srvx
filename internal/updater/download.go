package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
	"github.com/spl33t/srvx/srvx-go/internal/version"
	"golang.org/x/mod/semver"
)

func (c *Client) Apply(ctx context.Context, release Release, target string, feedback io.Writer) (bool, error) {
	if feedback == nil {
		feedback = io.Discard
	}
	if !version.Valid(release.Tag) || release.Draft || release.Prerelease || semver.Prerelease(release.Tag) != "" {
		return false, errors.New("для обновления нужен стабильный релиз")
	}
	// Match the cleanup worker's Executable(): Windows 8.3 aliases and junctions
	// must not produce different paths in the pending-update record.
	absolute, err := filepath.Abs(target)
	if err != nil {
		return false, err
	}
	target, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return false, fmt.Errorf("путь установленного бинарника: %w", err)
	}
	fmt.Fprintln(feedback, "[*] Проверяем способ установки srvx...")
	if err := c.checkSelfUpdate(ctx, target); err != nil {
		return false, fmt.Errorf("%w\n%s", err, release.URL())
	}
	platform, err := targets.For(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return false, err
	}
	name := platform.Archive()
	for _, asset := range []string{name, "SHA256SUMS"} {
		if err := release.asset(asset); err != nil {
			return false, err
		}
	}
	fmt.Fprintln(feedback, "[*] Загружаем SHA256SUMS из того же релиза...")
	response, err := c.get(ctx, c.assetURL(release.Tag, "SHA256SUMS"))
	if err != nil {
		return false, err
	}
	sums, readErr := readLimited(response.Body, maxMetadata)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("загрузка SHA256SUMS: HTTP %d", response.StatusCode)
	}
	if readErr != nil {
		return false, readErr
	}
	expected, err := checksum(sums, name)
	if err != nil {
		return false, err
	}
	archive, err := os.CreateTemp(filepath.Dir(target), ".srvx-go-download-")
	if err != nil {
		return false, fmt.Errorf("нет доступа для обновления рядом с бинарником: %w", err)
	}
	defer os.Remove(archive.Name())
	fmt.Fprintf(feedback, "[*] Загружаем %s (%s)...\n", release.Tag, name)
	response, err = c.get(ctx, c.assetURL(release.Tag, name))
	if err != nil {
		_ = archive.Close()
		return false, err
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		_ = archive.Close()
		return false, fmt.Errorf("загрузка архива: HTTP %d", response.StatusCode)
	}
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(archive, hash), io.LimitReader(response.Body, maxArchive+1))
	_ = response.Body.Close()
	closeErr := archive.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return false, err
	}
	if n > maxArchive {
		return false, errors.New("архив обновления слишком большой")
	}
	fmt.Fprintln(feedback, "[*] Проверяем SHA-256 архива...")
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return false, errors.New("контрольная сумма архива не совпадает с SHA256SUMS; установленный бинарник не изменён")
	}
	fmt.Fprintln(feedback, "[OK] Контрольная сумма совпадает.")
	fmt.Fprintln(feedback, "[*] Извлекаем только исполняемый файл и проверяем его версию и платформу...")
	stage, err := ExtractBinary(archive.Name(), filepath.Dir(target), platform)
	if err != nil {
		return false, err
	}
	defer os.Remove(stage)
	info, err := version.ReadFile(stage)
	if err != nil {
		return false, err
	}
	if info.Version != release.Tag || info.OS != platform.OS || info.Arch != platform.Arch {
		return false, errors.New("версия или платформа бинарника не соответствует релизу; установленный файл не изменён")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	fmt.Fprintln(feedback, "[OK] Версия и платформа бинарника подтверждены.")
	return installPrepared(ctx, target, stage, release.Tag, feedback)
}

func checksum(data []byte, name string) (string, error) {
	expected := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return "", errors.New("неверный формат SHA256SUMS")
		}
		if strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		digest, err := hex.DecodeString(fields[0])
		if err != nil || len(digest) != sha256.Size || expected != "" {
			return "", errors.New("неверная или повторная контрольная сумма архива")
		}
		expected = strings.ToLower(fields[0])
	}
	if expected == "" {
		return "", fmt.Errorf("в SHA256SUMS отсутствует %s", name)
	}
	return expected, nil
}

// ExtractBinary stages only the requested executable. Apply separately verifies
// the archive digest and checks the staged binary's version and platform.
func ExtractBinary(archive, dir string, target targets.Target) (path string, result error) {
	file, err := os.CreateTemp(dir, ".srvx-go-new-")
	if err != nil {
		return "", err
	}
	defer func() {
		result = errors.Join(result, file.Close())
		if result != nil {
			_ = os.Remove(file.Name())
		}
	}()
	binary := target.Binary
	found := false
	copyBinary := func(reader io.Reader) error {
		if found {
			return errors.New("архив содержит несколько исполняемых файлов")
		}
		found = true
		n, err := io.Copy(file, io.LimitReader(reader, maxBinary+1))
		if err == nil && (n == 0 || n > maxBinary) {
			err = errors.New("недопустимый размер бинарника")
		}
		return err
	}
	if target.Format == targets.ZIP {
		reader, err := zip.OpenReader(archive)
		if err != nil {
			return "", err
		}
		defer reader.Close()
		if len(reader.File) > 16 {
			return "", errors.New("слишком много файлов в архиве")
		}
		for _, entry := range reader.File {
			if entry.Name != binary {
				continue // Never extract paths, documentation or other entries.
			}
			if !entry.Mode().IsRegular() || entry.UncompressedSize64 > maxBinary {
				return "", errors.New("бинарник в архиве не является обычным файлом допустимого размера")
			}
			source, err := entry.Open()
			if err != nil {
				return "", err
			}
			err = copyBinary(source)
			_ = source.Close()
			if err != nil {
				return "", err
			}
		}
	} else {
		source, err := os.Open(archive)
		if err != nil {
			return "", err
		}
		defer source.Close()
		compressed, err := gzip.NewReader(source)
		if err != nil {
			return "", err
		}
		defer compressed.Close()
		bounded := &io.LimitedReader{R: compressed, N: maxBinary + maxMetadata + 1}
		reader := tar.NewReader(bounded)
		for count := 0; ; count++ {
			entry, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			if count >= 16 || entry.Size > maxBinary || bounded.N <= 0 {
				return "", errors.New("архив обновления превышает допустимый размер")
			}
			if entry.Name != binary {
				continue
			}
			if entry.Typeflag != tar.TypeReg && entry.Typeflag != tar.TypeRegA {
				return "", errors.New("бинарник в архиве не является обычным файлом")
			}
			if err := copyBinary(reader); err != nil {
				return "", err
			}
		}
		if _, err := io.Copy(io.Discard, bounded); err != nil || bounded.N <= 0 {
			return "", errors.Join(errors.New("повреждённый или слишком большой gzip-архив"), err)
		}
	}
	if !found {
		return "", errors.New("в архиве нет исполняемого файла srvx")
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	return file.Name(), nil
}
