#!/usr/bin/env bash
set -Eeuo pipefail
umask 022
export LC_ALL=C

fail() { echo "[!] $*" >&2; exit 1; }
trap 'echo "[!] Docker installation failed; fix the error above and run srvx install-docker again." >&2' ERR

echo '[*] Checking root access, OS and systemd...' >&2
[[ "$(id -u)" = 0 ]] || fail 'Requires root or auto_sudo=true.'
[[ -f /etc/os-release ]] || fail 'Cannot detect Linux distribution.'
source /etc/os-release
case "$ID" in
    ubuntu) codename=${UBUNTU_CODENAME:-${VERSION_CODENAME:-}} ;;
    debian) codename=${VERSION_CODENAME:-} ;;
    *) fail "Supported distributions: Ubuntu and Debian; found $ID." ;;
esac
[[ "$codename" =~ ^[a-z][a-z0-9-]*$ ]] || fail 'Cannot detect distribution codename.'
[[ -d /run/systemd/system ]] || fail 'Requires a running systemd.'
for tool in apt-get dpkg dpkg-query systemctl; do
    command -v "$tool" >/dev/null || fail "Required command not found: $tool."
done

installed() { [[ "$(dpkg-query -W -f='${Status}' "$1" 2>/dev/null || true)" = 'install ok installed' ]]; }
packages=(docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin)
missing=()
for package in "${packages[@]}"; do
    if ! installed "$package"; then missing+=("$package"); fi
done

if ((${#missing[@]})); then
    echo '[*] Checking for conflicting packages...' >&2
    conflicts=()
    for package in docker.io docker-compose docker-compose-v2 docker-doc docker-buildx podman-docker containerd runc; do
        if installed "$package"; then conflicts+=("$package"); fi
    done
    ((${#conflicts[@]} == 0)) || fail "Conflicting packages: ${conflicts[*]}. Migrate/remove them manually, then retry."
    if command -v docker >/dev/null && ! installed docker-ce-cli; then
        fail 'Found Docker outside the official apt packages. Migrate the existing installation manually, then retry.'
    fi

    echo '[*] Preparing the official Docker apt repository...' >&2
    export DEBIAN_FRONTEND=noninteractive
    apt-get update
    apt-get install -y --no-upgrade ca-certificates curl
    install -d -m 0755 /etc/apt/keyrings
    # Keep existing sources intact instead of creating duplicate sources.
    if [[ -e /etc/apt/sources.list.d/docker.list || -e /etc/apt/sources.list.d/docker.sources ]]; then
        echo '[*] Using the existing Docker repository; checking packages through apt.' >&2
    else
        key=$(mktemp)
        trap 'rm -f -- "$key"' EXIT
        curl -fsSL --retry 3 --connect-timeout 15 --max-time 120 "https://download.docker.com/linux/$ID/gpg" -o "$key"
        install -m 0644 "$key" /etc/apt/keyrings/docker.asc
        cat > /etc/apt/sources.list.d/docker.sources <<SOURCES
Types: deb
URIs: https://download.docker.com/linux/$ID
Suites: $codename
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
SOURCES
    fi
    apt-get update
    echo '[*] Installing Docker Engine, Compose and Buildx...' >&2
    apt-get install -y --no-upgrade "${missing[@]}"
else
    echo '[OK] Docker packages are already installed; skipping package installation.' >&2
fi

echo '[*] Enabling and starting Docker...' >&2
systemctl enable --now docker.service
echo '[*] Verifying the local Docker daemon, Compose and Buildx...' >&2
# Ignore a caller's DOCKER_HOST / Docker context: verify this server's daemon.
docker --host unix:///var/run/docker.sock info >/dev/null
docker --host unix:///var/run/docker.sock version
docker compose version
docker buildx version
echo '[OK] Docker Engine, Compose and Buildx are ready.' >&2
