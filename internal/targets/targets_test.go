package targets

import "testing"

func TestInstallerNames(t *testing.T) {
	want := map[string]bool{
		"srvx-windows-amd64-setup.exe": true, "srvx-windows-arm64-setup.exe": true,
		"srvx-linux-amd64.deb": true, "srvx-linux-arm64.deb": true,
		"srvx-linux-amd64.rpm": true, "srvx-linux-arm64.rpm": true,
		"srvx-darwin-universal.pkg": true,
	}
	for _, s := range Systems() {
		for _, p := range Installers(s) {
			for _, ext := range p.Suffixes {
				name := p.Base + ext
				if !want[name] {
					t.Fatal("unexpected package", name)
				}
				delete(want, name)
			}
		}
	}
	if len(want) != 0 || len(Installers("unsupported")) != 0 {
		t.Fatal("installer set", want)
	}
}
