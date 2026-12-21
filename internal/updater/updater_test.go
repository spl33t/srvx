package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/spl33t/srvx/srvx-go/internal/targets"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	client := NewClient()
	client.http, client.apiURL, client.downloadBase = server.Client(), server.URL+"/latest", server.URL+"/download"
	return client
}

func TestLatestRejectsUnstableAndInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		ok, absent bool
	}{
		{"stable", `{"tag_name":"v1.2.3"}`, 200, true, false},
		{"absent", `{}`, 404, false, true},
		{"rate limited", `private response body`, 429, false, false},
		{"prerelease", `{"tag_name":"v2.0.0-rc.1","prerelease":true}`, 200, false, false},
		{"draft", `{"tag_name":"v2.0.0","draft":true}`, 200, false, false},
		{"short tag", `{"tag_name":"v2"}`, 200, false, false},
		{"invalid tag", `{"tag_name":"../../file"}`, 200, false, false},
		{"invalid json", `<html>`, 200, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := client.Latest(t.Context())
			if (err == nil) != tc.ok || errors.Is(err, ErrNoRelease) != tc.absent {
				t.Fatalf("unexpected release result: %v", err)
			}
			if err != nil && strings.Contains(err.Error(), "private response body") {
				t.Fatal("server body leaked into diagnostics")
			}
		})
	}
}

func TestLatestBoundsResponsesAndRefusesHTTPRedirect(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/unsafe", http.StatusFound)
	})
	if _, err := client.Latest(t.Context()); err == nil {
		t.Fatal("HTTPS downgrade accepted")
	}
	if _, err := client.get(t.Context(), "http://127.0.0.1:1/unsafe"); err == nil {
		t.Fatal("insecure endpoint accepted")
	}
	if _, err := readLimited(strings.NewReader(strings.Repeat("x", maxMetadata+1)), maxMetadata); err == nil {
		t.Fatal("oversized metadata accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.Latest(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestChecksumsMustMatchExactlyOneAsset(t *testing.T) {
	name := "srvx-windows-amd64.zip"
	digest := strings.Repeat("a", 64)
	for _, valid := range []string{digest + "  " + name, strings.ToUpper(digest) + " *" + name} {
		if got, err := checksum([]byte(valid), name); err != nil || got != digest {
			t.Fatalf("valid checksum rejected: %q, %v", got, err)
		}
	}
	for _, invalid := range []string{"", "invalid " + name, digest + " other.zip", digest + " " + name + "\n" + digest + " " + name} {
		if _, err := checksum([]byte(invalid), name); err == nil {
			t.Fatal("missing, invalid or ambiguous checksum accepted")
		}
	}
}

func makeArchive(t *testing.T, data []byte, osName string, extra string) []byte {
	t.Helper()
	var output bytes.Buffer
	if osName == "windows" {
		writer := zip.NewWriter(&output)
		for _, entry := range []struct {
			name string
			data []byte
		}{{"srvx.exe", data}, {"../precious.txt", []byte("must not be extracted")}, {"README.md", []byte("documentation")}} {
			file, err := writer.Create(entry.name)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = file.Write(entry.data)
		}
		if extra != "" {
			file, _ := writer.Create(extra)
			_, _ = file.Write(data)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
	} else {
		compressed := gzip.NewWriter(&output)
		writer := tar.NewWriter(compressed)
		for _, entry := range []struct {
			name string
			data []byte
		}{{"srvx", data}, {"../precious.txt", []byte("must not be extracted")}, {"README.md", []byte("documentation")}} {
			if err := writer.WriteHeader(&tar.Header{Name: entry.name, Mode: 0755, Size: int64(len(entry.data)), Typeflag: tar.TypeReg}); err != nil {
				t.Fatal(err)
			}
			_, _ = writer.Write(entry.data)
		}
		if extra != "" {
			_ = writer.WriteHeader(&tar.Header{Name: extra, Mode: 0755, Size: int64(len(data)), Typeflag: tar.TypeReg})
			_, _ = writer.Write(data)
		}
		if err := errors.Join(writer.Close(), compressed.Close()); err != nil {
			t.Fatal(err)
		}
	}
	return output.Bytes()
}

func TestExtractionDoesNotWriteArchivePaths(t *testing.T) {
	for _, osName := range targets.Systems() {
		t.Run(osName, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "bin")
			_ = os.Mkdir(dir, 0700)
			precious := filepath.Join(root, "precious.txt")
			_ = os.WriteFile(precious, []byte("keep"), 0600)
			archive := filepath.Join(root, "archive")
			_ = os.WriteFile(archive, makeArchive(t, []byte("binary"), osName, ""), 0600)
			target, err := targets.For(osName, "amd64")
			if err != nil {
				t.Fatal(err)
			}
			stage, err := ExtractBinary(archive, dir, target)
			if err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(stage)
			original, _ := os.ReadFile(precious)
			if string(data) != "binary" || string(original) != "keep" {
				t.Fatal("archive extraction changed an unrelated file")
			}
			_ = os.Remove(stage)
			binary := target.Binary
			_ = os.WriteFile(archive, makeArchive(t, []byte("binary"), osName, binary), 0600)
			if _, err := ExtractBinary(archive, dir, target); err == nil {
				t.Fatal("duplicate binary accepted")
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 0 {
				t.Fatal("failed extraction left temporary files")
			}
		})
	}
}

func releaseClient(t *testing.T, archive []byte, digest string) (*Client, Release) {
	t.Helper()
	platform, err := targets.For(runtime.GOOS, runtime.GOARCH)
	name := platform.Archive()
	if err != nil {
		t.Fatal(err)
	}
	release := Release{Tag: "v1.2.3", Assets: []Asset{{Name: name, Size: int64(len(archive))}, {Name: "SHA256SUMS", Size: 100}}}
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(release)
		case "/download/v1.2.3/SHA256SUMS":
			_, _ = fmt.Fprintf(w, "%s  %s\n", digest, name)
		case "/download/v1.2.3/" + name:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	})
	return client, release
}

func TestBadChecksumPreservesInstalledFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "srvx")
	_ = os.WriteFile(target, []byte("original"), 0755)
	client, release := releaseClient(t, []byte("damaged archive"), strings.Repeat("a", 64))
	if _, err := client.Apply(t.Context(), release, target, io.Discard); err == nil {
		t.Fatal("checksum mismatch accepted")
	}
	data, _ := os.ReadFile(target)
	entries, _ := os.ReadDir(dir)
	if string(data) != "original" || len(entries) != 1 {
		t.Fatal("failed update changed installation or left downloads")
	}
}

func buildFixture(t *testing.T, dir, tag string) string {
	t.Helper()
	name := "srvx-" + tag
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(dir, name)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	flags := "-X=" + version.Module + "/internal/version.Value=" + tag + " -X=" + version.Module + "/internal/version.Stamp=" + version.StampValue(tag, "fixture", "unknown")
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags", flags, "-o", target, ".")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build update fixture: %v\n%s", err, output)
	}
	return target
}

func TestVerifiedUpdateOfRunningExecutable(t *testing.T) {
	fixtures := t.TempDir()
	old := buildFixture(t, fixtures, "v1.0.0")
	newPath := buildFixture(t, fixtures, "v1.2.3")
	newData, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	archive := makeArchive(t, newData, runtime.GOOS, "")
	digest := sha256.Sum256(archive)
	client, release := releaseClient(t, archive, hex.EncodeToString(digest[:]))
	root := t.TempDir()
	dir := filepath.Join(root, "bin with spaces")
	_ = os.Mkdir(dir, 0700)
	base := "srvx"
	if runtime.GOOS == "windows" {
		base += ".exe"
	}
	target := filepath.Join(dir, base)
	oldData, _ := os.ReadFile(old)
	_ = os.WriteFile(target, oldData, 0755)
	target = updateTestPath(t, target)
	for _, name := range []string{"srvx.toml", "password.txt", "my_key"} {
		_ = os.WriteFile(filepath.Join(dir, name), []byte("untouched fixture"), 0600)
	}
	_ = os.WriteFile(filepath.Join(root, "precious.txt"), []byte("keep"), 0600)
	running := exec.Command(target, "menu", "--project", dir)
	stdin, err := running.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	running.Stdout, running.Stderr = io.Discard, io.Discard
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- running.Wait() }()
	waited := false
	defer func() {
		_ = stdin.Close()
		if !waited {
			_ = running.Process.Kill()
			<-done
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	changed, err := client.Apply(ctx, release, target, io.Discard)
	if err != nil || !changed {
		t.Fatalf("verified update failed: %v", err)
	}
	info, err := version.ReadFile(target)
	if err != nil || info.Version != release.Tag || info.OS != runtime.GOOS || info.Arch != runtime.GOARCH {
		t.Fatalf("wrong installed binary: %+v, %v", info, err)
	}
	command := exec.CommandContext(ctx, target, "version", "--json")
	output, err := command.Output()
	if err != nil || json.Unmarshal(output, &info) != nil || info.Version != release.Tag {
		t.Fatalf("installed binary cannot run: %s (%v)", output, err)
	}
	select {
	case err := <-done:
		waited = true
		t.Fatalf("update terminated the running old instance: %v", err)
	default:
	}
	_, _ = io.WriteString(stdin, "0\n")
	_ = stdin.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waited = true
	for _, name := range []string{"srvx.toml", "password.txt", "my_key"} {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		if string(data) != "untouched fixture" {
			t.Fatalf("update modified %s", name)
		}
	}
	precious, _ := os.ReadFile(filepath.Join(root, "precious.txt"))
	if string(precious) != "keep" {
		t.Fatal("update extracted unrelated archive entries")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		markers, _ := filepath.Glob(filepath.Join(dir, ".srvx-go-old-*.exe.json"))
		if len(markers) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("temporary Windows backup was not cleaned after the old process exited")
		}
		time.Sleep(50 * time.Millisecond)
	}
	// A stale running instance must not roll the installed binary back.
	stage := filepath.Join(dir, "stale-update")
	_ = os.WriteFile(stage, oldData, 0755)
	changed, err = installPrepared(t.Context(), target, stage, "v1.0.0", io.Discard)
	if err != nil || changed {
		t.Fatalf("downgrade was installed: %v", err)
	}
	_ = os.Remove(stage)
	// Correct archive hashes must not authorize the wrong embedded version.
	wrongArchive := makeArchive(t, oldData, runtime.GOOS, "")
	wrongDigest := sha256.Sum256(wrongArchive)
	wrongClient, wrongRelease := releaseClient(t, wrongArchive, hex.EncodeToString(wrongDigest[:]))
	if _, err := wrongClient.Apply(t.Context(), wrongRelease, target, io.Discard); err == nil {
		t.Fatal("an archive with the wrong embedded version was installed")
	}
	info, err = version.ReadFile(target)
	if err != nil || info.Version != release.Tag {
		t.Fatal("failed binary validation changed the installed version")
	}
}

func TestInstallLockAndFailedReplacementPreserveBinary(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "installed")
	_ = os.WriteFile(target, []byte("original"), 0755)
	lock := flock.New(filepath.Join(dir, ".srvx-go.update.lock"))
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	_, err := installPrepared(t.Context(), target, filepath.Join(dir, "missing"), "v1.2.3", io.Discard)
	_ = lock.Close()
	if err == nil {
		t.Fatal("concurrent update was accepted")
	}
	if err := replace(target, filepath.Join(dir, "missing"), io.Discard); err == nil {
		t.Fatal("missing replacement accepted")
	}
	data, _ := os.ReadFile(target)
	if string(data) != "original" {
		t.Fatal("failed replacement did not restore original binary")
	}
}

func TestCleanupRefusesUnrelatedOrModifiedFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "srvx.exe")
	backup := filepath.Join(dir, ".srvx-go-old-test.exe")
	_ = os.WriteFile(target, []byte("current"), 0755)
	_ = os.WriteFile(backup, []byte("old"), 0755)
	digest, _ := fileHash(backup)
	marker := backup + ".json"
	writeRecord := func(record pendingUpdate) { data, _ := json.Marshal(record); _ = os.WriteFile(marker, data, 0600) }
	writeRecord(pendingUpdate{Target: target, Backup: backup, SHA256: "wrong"})
	if _, err := cleanupOnce(marker, target); err == nil {
		t.Fatal("modified backup was deleted")
	}
	writeRecord(pendingUpdate{Target: target, Backup: target, SHA256: digest})
	if _, err := cleanupOnce(marker, target); err == nil {
		t.Fatal("cleanup accepted the live executable as backup")
	}
	if _, err := cleanupOnce(filepath.Join(t.TempDir(), filepath.Base(marker)), target); err == nil {
		t.Fatal("cleanup accepted a different directory")
	}
	writeRecord(pendingUpdate{Target: target, Backup: backup, SHA256: digest})
	if done, err := cleanupOnce(marker, target); err != nil || !done {
		t.Fatalf("owned backup not cleaned: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("live executable was deleted")
	}
}

func TestNoticeCachesSuccessAndFailure(t *testing.T) {
	for _, status := range []int{200, 429} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var requests atomic.Int32
			client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"tag_name":"v1.2.3"}`)
			})
			path := filepath.Join(t.TempDir(), "update.json")
			var feedback bytes.Buffer
			notify(t.Context(), &feedback, "v1.0.0", path, client)
			notify(t.Context(), &feedback, "v1.0.0", path, client)
			if requests.Load() != 1 {
				t.Fatal("daily check repeated during the same day")
			}
			if status == 200 && !strings.Contains(feedback.String(), "srvx update") {
				t.Fatal("new release was not announced")
			}
			_ = saveCache(path, noticeCache{CheckedAt: time.Now().Add(-25 * time.Hour)})
			notify(t.Context(), &feedback, "v1.0.0", path, client)
			if requests.Load() != 2 {
				t.Fatal("expired check was not refreshed")
			}
		})
	}
}
