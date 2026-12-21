// Package version describes the executable, independently of project settings.
package version

import (
	"debug/buildinfo"
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"
)

const Module = "github.com/spl33t/srvx/srvx-go"

// Set by tools/build through -ldflags for release and development builds.
var Value = "dev"
var Commit = "unknown"
var BuiltAt = "unknown"
var Stamp string

var stampPattern = regexp.MustCompile(`SRVX_GO_METADATA_V1\|([0-9A-Za-z.+-]+)\|([0-9A-Za-z._-]+)\|([0-9A-Za-z:+._-]+)\|SRVX_GO_METADATA_END`)

func StampValue(tag, commit, builtAt string) string {
	return "SRVX_GO_METADATA_V1|" + tag + "|" + commit + "|" + builtAt + "|SRVX_GO_METADATA_END"
}

type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuiltAt   string `json:"builtAt"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	GoVersion string `json:"goVersion"`
}

func Current() Info {
	info := Info{Value, Commit, BuiltAt, runtime.GOOS, runtime.GOARCH, runtime.Version()}
	// This real use also keeps the linker-injected stamp in the executable.
	if fields := strings.Split(Stamp, "|"); len(fields) == 5 && fields[1] == Value {
		info.Commit, info.BuiltAt = fields[2], fields[3]
	}
	return info
}

func Valid(tag string) bool {
	core, _, _ := strings.Cut(tag, "-")
	core, _, _ = strings.Cut(core, "+")
	return semver.IsValid(tag) && strings.Count(core, ".") == 2
}

func Newer(candidate, current string) bool {
	return Valid(candidate) && (!Valid(current) || semver.Compare(candidate, current) > 0)
}

// PackageVersion is the version displayed by the Windows installer and
// updater, and the base version for the other native packages.
func PackageVersion(tag string) string {
	if tag == "dev" {
		return "0.0.0-dev"
	}
	return strings.TrimPrefix(semver.Canonical(tag), "v")
}

// ReadFile validates a downloaded Go executable without executing its code.
func ReadFile(path string) (Info, error) {
	file, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer file.Close()
	build, err := buildinfo.Read(file)
	if err != nil {
		return Info{}, fmt.Errorf("не удалось проверить Go-бинарник: %w", err)
	}
	if build.Path != Module {
		return Info{}, fmt.Errorf("бинарник не принадлежит srvx")
	}
	info := Info{GoVersion: build.GoVersion}
	for _, setting := range build.Settings {
		switch setting.Key {
		case "GOOS":
			info.OS = setting.Value
		case "GOARCH":
			info.Arch = setting.Value
		}
	}
	const limit = 128 << 20
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(data) > limit {
		return Info{}, fmt.Errorf("не удалось прочитать метаданные версии бинарника")
	}
	stamps := stampPattern.FindAllSubmatch(data, 3)
	if len(stamps) > 2 {
		return Info{}, fmt.Errorf("слишком много метаданных версии в бинарнике")
	}
	for _, fields := range stamps {
		tag := string(fields[1])
		if !Valid(tag) {
			continue
		}
		if info.Version != "" && info.Version != tag {
			return Info{}, fmt.Errorf("бинарник содержит противоречивые метаданные версии")
		}
		info.Version, info.Commit, info.BuiltAt = tag, string(fields[2]), string(fields[3])
	}
	if info.Version == "" {
		return Info{}, fmt.Errorf("в бинарнике нет метаданных версии srvx")
	}
	return info, nil
}
