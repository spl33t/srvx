#!/usr/bin/env bash
set -euo pipefail

fail() { echo "[!] $*" >&2; exit 1; }
[[ "$(id -u)" = 0 ]] || fail 'Нужен root или auto_sudo=true.'
[[ "$(uname -s)" = Linux ]] || fail 'Для серверного Docker нужен Linux.'
[[ -d /run/systemd/system ]] || fail 'Нужен запущенный systemd.'

if ! command -v docker >/dev/null; then
    missing=docker
elif ! docker compose version >/dev/null 2>&1; then
    missing=compose
else
    docker --host unix:///var/run/docker.sock info >/dev/null || fail 'Docker установлен, но локальный daemon недоступен. Проверьте службу Docker и повторите команду.'
    printf 'ready\n'
    exit 0
fi

mode=manual
if [[ -f /etc/os-release ]]; then
    source /etc/os-release
    case "${ID:-}" in ubuntu|debian) mode=auto ;; esac
fi
printf 'missing-%s %s\n' "$missing" "$mode"
