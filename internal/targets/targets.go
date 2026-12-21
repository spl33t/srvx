// Package targets describes release files shared by the CLI, builder and updater.
package targets

import (
	"fmt"
	"slices"
)

func Architectures() []string { return []string{"amd64", "arm64"} }

// OS is also the client OS selector for command registration.
type OS uint8

const (
	Windows OS = iota + 1
	Darwin
	Linux
)

func (os OS) String() string {
	for _, system := range systems {
		if system.id == os {
			return system.name
		}
	}
	return ""
}

type Format string

const (
	ZIP   Format = ".zip"
	TarGZ Format = ".tar.gz"
)

// The order also determines the default client list in the command catalog.
var systems = []struct {
	id           OS
	name, binary string
	format       Format
	packages     []string
}{
	{Windows, "windows", "srvx.exe", ZIP, []string{".exe"}},
	{Darwin, "darwin", "srvx", TarGZ, []string{".pkg"}},
	{Linux, "linux", "srvx", TarGZ, []string{".deb", ".rpm"}},
}

func Systems() []string {
	names := make([]string, len(systems))
	for i, s := range systems {
		names[i] = s.name
	}
	return names
}

type Target struct {
	OS, Arch, Binary string
	Format           Format
}

func For(system, arch string) (Target, error) {
	if slices.Contains(Architectures(), arch) {
		for _, s := range systems {
			if s.name == system {
				return Target{OS: system, Arch: arch, Binary: s.binary, Format: s.format}, nil
			}
		}
	}
	return Target{}, fmt.Errorf("платформа %s/%s не поддерживается", system, arch)
}

func (t Target) Directory() string { return t.OS + "-" + t.Arch }
func (t Target) Archive() string   { return "srvx-" + t.Directory() + string(t.Format) }

// CPack builds one universal package on macOS and separate packages elsewhere.
type Installer struct {
	Arch, Base string
	Suffixes   []string
}

func Installers(system string) []Installer {
	for _, s := range systems {
		if s.name != system {
			continue
		}
		arches := Architectures()
		if system == "darwin" {
			arches = []string{"universal"}
		}
		var result []Installer
		for _, arch := range arches {
			base := "srvx-" + system + "-" + arch
			if system == "windows" {
				base += "-setup"
			}
			result = append(result, Installer{Arch: arch, Base: base, Suffixes: slices.Clone(s.packages)})
		}
		return result
	}
	return nil
}
