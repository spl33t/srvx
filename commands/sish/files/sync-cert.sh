#!/bin/bash
set -euo pipefail
cd /opt/sish
umask 077
source ./settings
live="/opt/sish/letsencrypt/live/$PUBLIC_IP"
openssl x509 -in "$live/fullchain.pem" -noout -checkend 3600 >/dev/null
openssl x509 -in "$live/fullchain.pem" -noout -checkip "$PUBLIC_IP" >/dev/null
pending=$(mktemp /opt/sish/certs/.ip.XXXXXX)
previous=$(mktemp /opt/sish/certs/.previous.XXXXXX)
trap 'rm -f -- "$pending" "$previous"' EXIT
cat "$live/fullchain.pem" "$live/privkey.pem" > "$pending"
expected=$(openssl x509 -in "$live/fullchain.pem" -noout -fingerprint -sha256)
public_matches() {
    local actual
    actual=$(timeout 3 openssl s_client -connect "$PUBLIC_IP:443" -noservername -verify_return_error -verify_ip "$PUBLIC_IP" -showcerts </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256 2>/dev/null) && test "$actual" = "$expected"
}
if cmp -s "$pending" /opt/sish/certs/ip.pem && public_matches; then
    echo '[OK] TLS-прокси уже использует текущий сертификат.' >&2
    exit 0
fi
if test -f certs/ip.pem; then cp certs/ip.pem "$previous"; fi
rollback() {
    if test -s "$previous"; then mv -f -- "$previous" certs/ip.pem; else rm -f certs/ip.pem; fi
}
mv -f -- "$pending" certs/ip.pem
if ! docker compose exec -T tls haproxy -c -f /usr/local/etc/haproxy/haproxy.cfg; then
    rollback
    exit 1
fi
if ! docker compose kill -s USR2 tls; then rollback; exit 1; fi
for attempt in {1..30}; do
    if public_matches; then
        echo '[OK] Публичный HTTPS отдал новый доверенный сертификат без SNI.' >&2
        echo '[OK] Новый сертификат подхвачен HAProxy без перезапуска sish.' >&2
        exit 0
    fi
    sleep 0.2
done
rollback
if test -s certs/ip.pem; then docker compose kill -s USR2 tls || true; fi
echo '[!] HAProxy не подтвердил новый сертификат; восстановлен предыдущий PEM.' >&2
exit 1
