package updater

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
)

func TestPackageManagerBlocksDownloadsAndChangesUpdateHints(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "srvx")
	if err := os.WriteFile(target, []byte("managed"), 0755); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	client := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(500)
	})
	platform, err := targets.For(runtime.GOOS, runtime.GOARCH)
	name := platform.Archive()
	if err != nil {
		t.Fatal(err)
	}
	release := Release{Tag: "v1.2.3", Assets: []Asset{{Name: name}, {Name: "SHA256SUMS"}}}
	cache := filepath.Join(t.TempDir(), "notice.json")
	if err := saveCache(cache, noticeCache{CheckedAt: time.Now(), Tag: release.Tag}); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"deb", "rpm"} {
		var checked string
		client.packageOwner = func(_ context.Context, path string) (string, error) {
			checked = path
			return format, nil
		}
		want := "srvx-linux-" + runtime.GOARCH + "." + format
		var notice, feedback bytes.Buffer
		notify(t.Context(), &notice, "v1.0.0", cache, client)
		changed, err := client.Apply(t.Context(), release, target, &feedback)
		if changed || err == nil || !strings.Contains(err.Error(), release.URL()) || !samePath(checked, resolved) {
			t.Fatalf("managed update: changed=%v, target=%q, err=%v", changed, checked, err)
		}
		for _, message := range []string{notice.String(), client.UpdateHint(t.Context()), err.Error()} {
			if !strings.Contains(message, want) || strings.Contains(message, "srvx update") {
				t.Fatalf("wrong instructions for %s: %s", format, message)
			}
		}
		if strings.Contains(feedback.String(), "Загружаем") {
			t.Fatal("announced a download for a managed binary")
		}
	}
	client.packageOwner = func(context.Context, string) (string, error) { return "", context.DeadlineExceeded }
	if changed, err := client.Apply(t.Context(), release, target, io.Discard); changed || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ignored ownership check error: %v", err)
	}
	client.packageOwner = func(context.Context, string) (string, error) { return "", nil }
	var portable bytes.Buffer
	notify(t.Context(), &portable, "v1.0.0", cache, client)
	if !strings.Contains(portable.String(), "srvx update") {
		t.Fatalf("shared notice cache confused portable and managed copies: %s", portable.String())
	}
	data, err := os.ReadFile(target)
	entries, listErr := os.ReadDir(dir)
	if err != nil || listErr != nil || string(data) != "managed" || len(entries) != 1 || requests.Load() != 0 {
		t.Fatal("ownership check downloaded an asset or changed the installation")
	}
}
