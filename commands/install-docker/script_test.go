package installdocker

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testBash(t *testing.T) string {
	t.Helper()
	bash := ""
	if runtime.GOOS == "windows" {
		candidate := filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
		if _, err := os.Stat(candidate); err == nil {
			bash = candidate
		}
	} else {
		bash, _ = exec.LookPath("bash")
	}
	if bash == "" {
		t.Skip("requires Bash (Git Bash on Windows)")
	}
	return bash
}

// Run the actual installer with isolated filesystem paths and fake system tools.
// No package manager, service or Docker daemon on the test host is touched.
func TestInstallerScript(t *testing.T) {
	bash := testBash(t)
	for _, tt := range []struct {
		name, distro, packages, failure string
		wantError, wantInstall          bool
	}{
		{name: "fresh Ubuntu", distro: "ubuntu", wantInstall: true},
		{name: "fresh Debian", distro: "debian", wantInstall: true},
		{name: "already installed", distro: "ubuntu", packages: "docker-ce\ndocker-ce-cli\ncontainerd.io\ndocker-buildx-plugin\ndocker-compose-plugin\n"},
		{name: "missing plugins", distro: "debian", packages: "docker-ce\ndocker-ce-cli\ncontainerd.io\n", wantInstall: true},
		{name: "existing repository", distro: "debian", wantInstall: true},
		{name: "conflicting runtime", distro: "ubuntu", packages: "containerd\n", wantError: true},
		{name: "unmanaged Docker", distro: "ubuntu", wantError: true},
		{name: "unsupported OS", distro: "fedora", wantError: true},
		{name: "package error", distro: "debian", failure: "apt", wantError: true, wantInstall: true},
		{name: "daemon error", distro: "ubuntu", failure: "daemon", wantError: true, wantInstall: true},
		{name: "service error", distro: "ubuntu", failure: "systemctl", wantError: true, wantInstall: true},
		{name: "Compose error", distro: "ubuntu", failure: "compose", wantError: true, wantInstall: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.ToSlash(dir)
			if runtime.GOOS == "windows" {
				root = "/" + strings.ToLower(root[:1]) + root[2:]
			}
			write := func(name, body string) {
				t.Helper()
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			for _, path := range []string{"systemd", "sources", "bin"} {
				if err := os.MkdirAll(filepath.Join(dir, path), 0755); err != nil {
					t.Fatal(err)
				}
			}
			write("release", "ID="+tt.distro+"\nVERSION_CODENAME=bookworm\n")
			if tt.name == "existing repository" {
				write("sources/docker.sources", "existing repository settings\n")
			}
			write("packages", tt.packages)
			write("trace", "")
			write("bin/id", "#!/bin/bash\necho 0\n")
			write("bin/dpkg", "#!/bin/bash\necho amd64\n")
			write("bin/dpkg-query", `#!/bin/bash
if grep -Fxq -- "${@: -1}" "$SRVX_DOCKER_TEST_ROOT/packages"; then
    printf 'install ok installed'
else
    exit 1
fi
`)
			write("bin/apt-get", `#!/bin/bash
echo "apt-get $*" >> "$SRVX_DOCKER_TEST_ROOT/trace"
if [[ "$1" = install && "$*" = *docker* ]]; then
    [[ "$SRVX_DOCKER_TEST_FAILURE" != apt ]] || exit 42
    cp "$SRVX_DOCKER_TEST_ROOT/docker.ready" "$SRVX_DOCKER_TEST_ROOT/bin/docker"
fi
`)
			write("bin/systemctl", `#!/bin/bash
echo "systemctl $*" >> "$SRVX_DOCKER_TEST_ROOT/trace"
if [[ "$SRVX_DOCKER_TEST_FAILURE" = systemctl ]]; then exit 44; fi
`)
			docker := `#!/bin/bash
echo "docker $*" >> "$SRVX_DOCKER_TEST_ROOT/trace"
if [[ "$SRVX_DOCKER_TEST_FAILURE" = daemon && "$*" = *info ]]; then exit 43; fi
if [[ "$SRVX_DOCKER_TEST_FAILURE" = compose && "$1" = compose ]]; then exit 45; fi
echo 'test version'
`
			write("docker.ready", docker)
			if strings.Contains(tt.packages, "docker-ce-cli\n") || tt.name == "unmanaged Docker" {
				write("bin/docker", docker)
			}
			write("bin/curl", `#!/bin/bash
while (($#)); do
    if [[ "$1" = -o ]]; then printf 'test key' > "$2"; exit; fi
    shift
done
exit 1
`)
			body := strings.NewReplacer(
				"\r\n", "\n", "/etc/os-release", root+"/release",
				"/run/systemd/system", root+"/systemd",
				"/etc/apt/keyrings", root+"/keyrings",
				"/etc/apt/sources.list.d", root+"/sources",
			).Replace(installer)
			write("install.sh", body)
			cmd := exec.CommandContext(t.Context(), bash, "--noprofile", "--norc", "-c",
				`
# Keep the host's Docker and package managers out of the simulated server.
# Only these harmless utilities may delegate to the host; administrative tools
# are supplied by the fixture above.
export PATH=/usr/bin:/bin
for tool in bash grep cp install mktemp rm cat; do
    tool_path=$(command -v "$tool") || exit 1
    printf '#!/bin/bash\nexec %q "$@"\n' "$tool_path" > "$SRVX_DOCKER_TEST_ROOT/bin/$tool"
    chmod +x "$SRVX_DOCKER_TEST_ROOT/bin/$tool"
done
export PATH="$SRVX_DOCKER_TEST_ROOT/bin"
exec bash "$SRVX_DOCKER_TEST_ROOT/install.sh"
`)
			cmd.Env = append(os.Environ(), "SRVX_DOCKER_TEST_ROOT="+root, "SRVX_DOCKER_TEST_FAILURE="+tt.failure)
			output, err := cmd.CombinedOutput()
			trace, readErr := os.ReadFile(filepath.Join(dir, "trace"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if (err != nil) != tt.wantError {
				t.Fatalf("result=%v\n%s\ntrace:\n%s", err, output, trace)
			}
			if strings.Contains(string(trace), "apt-get install -y --no-upgrade docker") != tt.wantInstall {
				t.Fatalf("unexpected package installation:\n%s\n%s", trace, output)
			}
			if tt.wantError && strings.Contains(string(output), "[OK] Docker Engine, Compose and Buildx are ready.") {
				t.Fatal("failure reported success")
			}
			if !tt.wantError && (!strings.Contains(string(trace), "systemctl enable --now docker.service") || !strings.Contains(string(trace), "docker --host unix:///var/run/docker.sock info")) {
				t.Fatalf("daemon was not started and verified:\n%s", trace)
			}
			if tt.name == "missing plugins" && strings.Contains(string(trace), "--no-upgrade docker-ce") {
				t.Fatalf("existing engine was included in package installation:\n%s", trace)
			}
			if tt.name == "existing repository" {
				settings, err := os.ReadFile(filepath.Join(dir, "sources", "docker.sources"))
				if err != nil || string(settings) != "existing repository settings\n" {
					t.Fatal("existing repository settings were overwritten")
				}
			}
		})
	}
}

func TestDockerCheckScript(t *testing.T) {
	bash := testBash(t)
	for _, tt := range []struct {
		name, distro, state, want string
		wantError                 bool
	}{
		{name: "missing Docker on Ubuntu", distro: "ubuntu", state: "docker", want: "missing-docker auto"},
		{name: "missing Docker on Debian", distro: "debian", state: "docker", want: "missing-docker auto"},
		{name: "missing Compose", distro: "ubuntu", state: "compose", want: "missing-compose auto"},
		{name: "unsupported distribution", distro: "fedora", state: "docker", want: "missing-docker manual"},
		{name: "unknown distribution", state: "docker", want: "missing-docker manual"},
		{name: "ready", distro: "ubuntu", want: "ready"},
		{name: "ready on other distribution", distro: "fedora", want: "ready"},
		{name: "daemon unavailable", distro: "ubuntu", state: "daemon", wantError: true},
		{name: "systemd unavailable", distro: "ubuntu", state: "systemd", wantError: true},
		{name: "not root", distro: "ubuntu", state: "root", wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.ToSlash(dir)
			if runtime.GOOS == "windows" {
				root = "/" + strings.ToLower(root[:1]) + root[2:]
			}
			if tt.state != "systemd" {
				if err := os.Mkdir(filepath.Join(dir, "systemd"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			if tt.distro != "" {
				if err := os.WriteFile(filepath.Join(dir, "release"), []byte("ID="+tt.distro+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			body := strings.NewReplacer("\r\n", "\n", "/etc/os-release", root+"/release", "/run/systemd/system", root+"/systemd").Replace(checker)
			if err := os.WriteFile(filepath.Join(dir, "check.sh"), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), bash, "--noprofile", "--norc", "-c", `
id() { if [[ "$SRVX_DOCKER_TEST_FAILURE" = root ]]; then echo 1000; else echo 0; fi; }
uname() { echo Linux; }
command() {
    if [[ "$1" = -v && "$2" = docker ]]; then
        [[ "$SRVX_DOCKER_TEST_FAILURE" != docker ]]
    else
        builtin command "$@"
    fi
}
docker() {
    if [[ "$1" = compose ]]; then
        [[ "$SRVX_DOCKER_TEST_FAILURE" != compose ]]
    elif [[ "$*" = '--host unix:///var/run/docker.sock info' ]]; then
        [[ "$SRVX_DOCKER_TEST_FAILURE" != daemon ]]
    else
        return 99
    fi
}
source "$SRVX_DOCKER_TEST_ROOT/check.sh"
`)
			cmd.Env = append(os.Environ(), "SRVX_DOCKER_TEST_ROOT="+root, "SRVX_DOCKER_TEST_FAILURE="+tt.state)
			var feedback strings.Builder
			cmd.Stderr = &feedback
			output, err := cmd.Output()
			if (err != nil) != tt.wantError || strings.TrimSpace(string(output)) != tt.want {
				t.Fatalf("result=%v stdout=%q stderr=%s", err, output, &feedback)
			}
			if tt.wantError && !strings.Contains(feedback.String(), "[!]") {
				t.Fatal("check failed without explaining the cause")
			}
		})
	}
}
