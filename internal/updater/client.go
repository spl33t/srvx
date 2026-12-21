// Package updater downloads and installs verified official srvx releases.
package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/version"
	"golang.org/x/mod/semver"
)

const repository = "spl33t/srvx"
const maxArchive = 128 << 20
const maxBinary = 128 << 20
const maxMetadata = 1 << 20

var ErrNoRelease = errors.New("стабильный публичный релиз пока не найден")

type Asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type Release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

func (r Release) URL() string {
	return "https://github.com/" + repository + "/releases/tag/" + url.PathEscape(r.Tag)
}

type Client struct {
	http         *http.Client
	apiURL       string
	downloadBase string
	packageOwner func(context.Context, string) (string, error)
}

func NewClient() *Client {
	return &Client{
		http:         &http.Client{Timeout: 2 * time.Minute},
		apiURL:       "https://api.github.com/repos/" + repository + "/releases/latest",
		downloadBase: "https://github.com/" + repository + "/releases/download",
		packageOwner: systemPackage,
	}
}

func (c *Client) get(ctx context.Context, address string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return nil, errors.New("обновления загружаются только по HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "srvx/"+version.Value)
	if address == c.apiURL {
		req.Header.Set("Accept", "application/vnd.github+json")
	} else {
		req.Header.Set("Accept", "application/octet-stream")
	}
	client := *c.http
	previousRedirect := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("небезопасное перенаправление при обновлении")
		}
		if previousRedirect != nil {
			return previousRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("слишком много перенаправлений")
		}
		return nil
	}
	return client.Do(req)
}

func (c *Client) Latest(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	response, err := c.get(ctx, c.apiURL)
	if err != nil {
		return Release{}, fmt.Errorf("проверить GitHub Releases: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return Release{}, ErrNoRelease
	}
	if response.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub Releases: HTTP %d", response.StatusCode)
	}
	data, err := readLimited(response.Body, maxMetadata)
	if err != nil {
		return Release{}, err
	}
	var release Release
	if err := json.Unmarshal(data, &release); err != nil {
		return Release{}, errors.New("GitHub вернул некорректное описание релиза")
	}
	if !version.Valid(release.Tag) || release.Draft || release.Prerelease || semver.Prerelease(release.Tag) != "" {
		return Release{}, errors.New("GitHub Latest не содержит стабильную версию вида v1.2.3")
	}
	return release, nil
}

func readLimited(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("ответ обновления превышает допустимый размер")
	}
	return data, err
}

func assetName(osName, arch string) (string, error) {
	if (osName != "windows" && osName != "linux" && osName != "darwin") || (arch != "amd64" && arch != "arm64") {
		return "", fmt.Errorf("обновление для %s/%s не поддерживается", osName, arch)
	}
	ext := ".tar.gz"
	if osName == "windows" {
		ext = ".zip"
	}
	return "srvx-" + osName + "-" + arch + ext, nil
}

func (r Release) asset(name string) error {
	found := 0
	for _, asset := range r.Assets {
		if asset.Name == name {
			found++
			limit := int64(maxArchive)
			if name == "SHA256SUMS" {
				limit = maxMetadata
			}
			if asset.Size < 0 || asset.Size > limit {
				return fmt.Errorf("неверный размер файла релиза %s", name)
			}
		}
	}
	if found != 1 {
		return fmt.Errorf("в релизе должен быть ровно один файл %s", name)
	}
	return nil
}

func (c *Client) assetURL(tag, name string) string {
	return strings.TrimRight(c.downloadBase, "/") + "/" + url.PathEscape(tag) + "/" + url.PathEscape(name)
}
