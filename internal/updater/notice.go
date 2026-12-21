package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/version"
)

type noticeCache struct {
	CheckedAt time.Time `json:"checkedAt"`
	Tag       string    `json:"tag"`
}

func cachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "srvx-go")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "update.json"), nil
}

func saveCache(path string, cache noticeCache) error {
	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	return platform.AtomicWrite(path, data, 0600)
}

// Notify is called only for interactive, versioned binaries. A failed daily
// check is cached too, so connectivity problems cannot slow every SSH launch.
func Notify(ctx context.Context, feedback io.Writer, current string) {
	path, err := cachePath()
	if err != nil {
		fmt.Fprintln(feedback, "[*] Проверка обновлений пропущена: недоступен каталог кэша.")
		return
	}
	notify(ctx, feedback, current, path, NewClient())
}

func notify(ctx context.Context, feedback io.Writer, current, path string, client *Client) {
	lock := flock.New(path + ".lock")
	locked, err := lock.TryLock()
	if err != nil || !locked {
		_ = lock.Close()
		return
	}
	defer lock.Close()
	now := time.Now()
	var cache noticeCache
	data, err := os.ReadFile(path)
	fresh := err == nil && json.Unmarshal(data, &cache) == nil && !cache.CheckedAt.After(now) && now.Sub(cache.CheckedAt) < 24*time.Hour
	if !fresh {
		fmt.Fprintln(feedback, "[*] Проверяем наличие новой версии srvx...")
		requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		release, err := client.Latest(requestCtx)
		cancel()
		cache = noticeCache{CheckedAt: now}
		if err == nil {
			cache.Tag = release.Tag
		} else if errors.Is(err, ErrNoRelease) {
			fmt.Fprintln(feedback, "[*] Стабильный публичный релиз пока недоступен. Продолжаем работу.")
		} else {
			fmt.Fprintln(feedback, "[*] Проверить обновления сейчас не удалось. Продолжаем работу.")
		}
		if err := saveCache(path, cache); err != nil {
			fmt.Fprintln(feedback, "[*] Не удалось сохранить результат проверки обновлений в кэш.")
		}
		if err == nil && !version.Newer(cache.Tag, current) {
			fmt.Fprintln(feedback, "[OK] Более новой стабильной версии нет.")
		}
	}
	if version.Newer(cache.Tag, current) {
		fmt.Fprintf(feedback, "[!] Доступна новая версия srvx %s (установлена %s). %s\n", cache.Tag, current, client.UpdateHint(ctx))
	}
}
