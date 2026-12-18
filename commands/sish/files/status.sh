#!/bin/bash
set -euo pipefail
test -f /opt/sish/.srvx-managed || { echo '[!] sish ещё не установлен: srvx sish install' >&2; exit 1; }
cd /opt/sish
source ./settings
docker compose ps
for service in sish tls; do
    id=$(docker compose ps -q "$service")
    test -n "$id" && test "$(docker inspect -f '{{.State.Running}}' "$id")" = true
done
openssl x509 -in "letsencrypt/live/$PUBLIC_IP/fullchain.pem" -noout -subject -issuer -dates -serial -ext subjectAltName
openssl x509 -in "letsencrypt/live/$PUBLIC_IP/fullchain.pem" -noout -checkend 86400 >/dev/null
openssl x509 -in "letsencrypt/live/$PUBLIC_IP/fullchain.pem" -noout -checkip "$PUBLIC_IP" >/dev/null
expected=$(openssl x509 -in "letsencrypt/live/$PUBLIC_IP/fullchain.pem" -noout -fingerprint -sha256)
actual=$(timeout 5 openssl s_client -connect "$PUBLIC_IP:443" -noservername -verify_return_error -verify_ip "$PUBLIC_IP" -showcerts </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256)
test "$expected" = "$actual" || { echo '[!] Сертификат на публичном HTTPS отличается от файла Certbot.' >&2; exit 1; }
systemctl is-enabled docker srvx-sish-renew.timer
systemctl is-active srvx-sish-renew.timer
systemctl list-timers srvx-sish-renew.timer --no-pager
if systemctl is-failed --quiet srvx-sish-renew.service; then
    echo '[!] Последнее продление сертификата завершилось ошибкой; journalctl -u srvx-sish-renew.service' >&2
    exit 1
fi
echo '[OK] Контейнеры запущены, сертификат действителен, таймер продления активен.' >&2
