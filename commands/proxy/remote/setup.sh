#!/usr/bin/env bash
set -euo pipefail
if [ "$(id -u)" != 0 ]; then
    echo 'srvx proxy setup requires root/sudo.' >&2
    exit 1
fi
if ! command -v systemctl >/dev/null || ! [ -d /run/systemd/system ]; then
    echo 'srvx proxy requires Linux with systemd (Debian/Ubuntu recommended).' >&2
    exit 1
fi
manager=$1
if ! command -v python3 >/dev/null || ! command -v curl >/dev/null; then
    if ! command -v apt-get >/dev/null; then
        echo 'Install python3, curl, ca-certificates and rerun setup.' >&2
        exit 1
    fi
    apt-get update
    apt-get install -y python3 curl ca-certificates
fi
case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo 'Supported server architectures: x86_64, arm64.' >&2; exit 1 ;;
esac
install -d -m 755 /usr/local/lib/srvx-proxy
if ! [ -x /usr/local/lib/srvx-proxy/caddy ]; then
    stage=$(mktemp -d)
    trap 'rm -f -- "$stage/caddy"; rmdir -- "$stage"' EXIT
    curl --fail --location --retry 3 "https://caddyserver.com/api/download?os=linux&arch=$arch" -o "$stage/caddy"
    chmod 755 "$stage/caddy"
    "$stage/caddy" version
    install -m 755 "$stage/caddy" /usr/local/lib/srvx-proxy/caddy
fi
if ! id srvx-proxy >/dev/null 2>&1; then
    useradd --system --user-group --home-dir /var/lib/srvx-proxy --shell /usr/sbin/nologin srvx-proxy
fi
install -d -m 755 /var/lib/srvx-proxy
install -d -m 700 -o srvx-proxy -g srvx-proxy /var/lib/srvx-proxy/data /var/lib/srvx-proxy/config
install -m 755 "$manager" /usr/local/lib/srvx-proxy/manage.py
python3 /usr/local/lib/srvx-proxy/manage.py init
cat > /etc/systemd/system/srvx-proxy.service <<'UNIT'
[Unit]
Description=srvx HTTPS proxy (Caddy)
After=network-online.target
Wants=network-online.target

[Service]
User=srvx-proxy
Group=srvx-proxy
Environment=XDG_DATA_HOME=/var/lib/srvx-proxy/data
Environment=XDG_CONFIG_HOME=/var/lib/srvx-proxy/config
ExecStartPre=+/usr/bin/python3 /usr/local/lib/srvx-proxy/manage.py init
ExecStart=/usr/local/lib/srvx-proxy/caddy run --config /run/srvx-proxy/caddy.json
ExecReload=/usr/local/lib/srvx-proxy/caddy reload --config /run/srvx-proxy/caddy.json --address 127.0.0.1:20191
Restart=on-failure
RestartSec=3
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/srvx-proxy/data /var/lib/srvx-proxy/config
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now srvx-proxy.service
for attempt in $(seq 1 20); do
    if python3 /usr/local/lib/srvx-proxy/manage.py check >/dev/null 2>&1; then break; fi
    sleep 1
done
python3 /usr/local/lib/srvx-proxy/manage.py check
echo 'Open the chosen HTTPS port in your firewall. Public ACME certificates also require inbound TCP 80 (or TCP 443).'
