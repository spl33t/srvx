#!/bin/bash
set -euo pipefail
cd /opt/sish
exec 9>/run/lock/srvx-sish.lock
flock -w 300 9
echo '[*] Проверяем продление IP-сертификата sish...' >&2
docker compose run --rm --no-deps certbot renew --quiet
bash /opt/sish/sync-cert.sh
echo '[OK] Проверка продления сертификата завершена.' >&2
