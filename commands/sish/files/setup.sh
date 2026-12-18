#!/bin/bash
set -euo pipefail
umask 077
payload=$1
source "$payload/settings"
fail() { echo "[!] $*" >&2; exit 1; }
trap 'echo "[!] Установка sish прервана. Конфигурация и журналы сохранены в /opt/sish; повторите sish install после устранения причины." >&2' ERR

echo '[*] Проверяем ОС, Docker, публичный IP и занятые порты...' >&2
test "$(id -u)" = 0 || fail 'нужен root или auto_sudo=true'
test "$(uname -s)" = Linux || fail 'нужен Linux'
for command in docker systemctl ss ip openssl tar flock ssh-keygen timeout; do
    if ! command -v "$command" >/dev/null; then
        if [[ "$command" = docker ]]; then fail 'Docker не установлен. Для Ubuntu/Debian выполните srvx install-docker, затем повторите sish install.'; fi
        fail "не найдена команда $command"
    fi
done
test -d /run/systemd/system || fail 'нужен запущенный systemd'
docker info >/dev/null
docker compose version || fail 'Docker Compose недоступен. Для Ubuntu/Debian выполните srvx install-docker, затем повторите sish install.'
ip -4 -o addr show | awk '{split($4,a,"/"); print a[1]}' | grep -Fxq "$PUBLIC_IP" || fail "IPv4 $PUBLIC_IP должен быть назначен интерфейсу VPS; проверьте --ip"
exec 9>/run/lock/srvx-sish.lock
flock -w 30 9 || fail 'установка или продление sish уже выполняется'

if test -e /opt/sish && ! test -f /opt/sish/.srvx-managed; then
    fail '/opt/sish уже существует и не принадлежит srvx; каталог оставлен без изменений'
fi
if test -f /opt/sish/settings; then
    previous_ip=$(bash -c 'source /opt/sish/settings; printf "%s" "$PUBLIC_IP"')
    test "$previous_ip" = "$PUBLIC_IP" || fail "установка уже настроена на $previous_ip; смена IP требует отдельной миграции"
else
    while read -r port; do
        if [[ "$port" = 80 || "$port" = 443 || "$port" = 2222 || "$port" = 8080 || "$port" = 18080 ]] || ((port >= 8443 && port <= 8499)); then
            fail "TCP-порт $port занят; существующий сервис оставлен без изменений"
        fi
    done < <(ss -H -ltn | awk '{n=split($4,a,":"); print a[n]}' | sort -nu)
fi
echo '[OK] Необходимые порты доступны. Обычный SSH и другие контейнеры сохраняются.' >&2
if command -v ufw >/dev/null; then LC_ALL=C ufw status; fi
if command -v nft >/dev/null; then
    echo '[*] Проверяем наличие правил nftables; существующие правила не удаляются.' >&2
    nft list tables
fi

mkdir -p /opt/sish/{config,keys,pubkeys,certs,letsencrypt,acme-work,acme-logs}
chmod 700 /opt/sish /opt/sish/{keys,pubkeys,certs,letsencrypt,acme-work,acme-logs}
printf 'srvx-sish-v1\n' > /opt/sish/.srvx-managed
install -m 600 "$payload/settings" /opt/sish/settings
install -m 600 "$payload/client.pub" "/opt/sish/pubkeys/$KEY_ID.pub"
install -m 600 "$payload/compose.yaml" /opt/sish/compose.yaml
install -m 600 "$payload/README.md" /opt/sish/README.md
for script in renew.sh sync-cert.sh; do install -m 700 "$payload/$script" "/opt/sish/$script"; done
cd /opt/sish

echo '[*] Загружаем закреплённые Docker-образы sish, HAProxy и Certbot...' >&2
docker compose --profile maintenance pull
if ! test -s keys/ssh_key; then
    echo '[*] Создаём постоянный SSH host key sish...' >&2
    ssh-keygen -q -t ed25519 -N '' -f keys/ssh_key
    # sish reads every file under /keys, so the .pub file lives outside it.
    mv keys/ssh_key.pub /opt/sish/host_key.pub
fi

if ! test -s certs/ip.pem; then
    # Only port 80 is needed to bootstrap a real certificate. No temporary
    # self-signed certificate is created or exposed.
    sed '/^frontend https/,$d' "$payload/haproxy.cfg" > config/haproxy.cfg
fi
docker compose run --rm --no-deps tls haproxy -c -f /usr/local/etc/haproxy/haproxy.cfg
docker compose config --quiet
docker compose up -d sish tls
http_ready=false
for attempt in {1..30}; do
    if (exec 3<>"/dev/tcp/$PUBLIC_IP/80") 2>/dev/null; then http_ready=true; break; fi
    sleep 0.2
done
if ! "$http_ready"; then
    docker compose logs --tail=30 sish tls >&2
    fail 'HAProxy не открыл порт 80; выпуск сертификата не запускался'
fi
ssh_ready=false
for attempt in {1..30}; do
    if (exec 3<>"/dev/tcp/$PUBLIC_IP/2222") 2>/dev/null; then ssh_ready=true; break; fi
    sleep 0.2
done
if ! "$ssh_ready"; then
    docker compose logs --tail=30 sish >&2
    fail 'sish не открыл порт 2222; выпуск сертификата не запускался'
fi

if command -v ufw >/dev/null && LC_ALL=C ufw status | grep -q '^Status: active'; then
    echo '[*] Добавляем разрешения UFW только для портов sish на публичном IP...' >&2
    for port in 80 443 2222 8443:8499; do ufw allow proto tcp to "$PUBLIC_IP" port "$port"; done
fi

echo '[*] Получаем или проверяем IP-сертификат Let’s Encrypt (shortlived)...' >&2
email_args=(--register-unsafely-without-email)
if test -n "$ACME_EMAIL"; then email_args=(--email "$ACME_EMAIL"); fi
docker compose run --rm --no-deps certbot certonly \
    --non-interactive --agree-tos "${email_args[@]}" \
    --server https://acme-v02.api.letsencrypt.org/directory \
    --required-profile shortlived --standalone \
    --http-01-address 127.0.0.1 --http-01-port 18080 \
    --ip-address "$PUBLIC_IP" --cert-name "$PUBLIC_IP" --keep-until-expiring

install -m 600 "$payload/haproxy.cfg" config/haproxy.cfg
bash /opt/sish/sync-cert.sh
docker compose exec -T tls haproxy -c -f /usr/local/etc/haproxy/haproxy.cfg
docker compose kill -s USR2 tls
docker compose up -d sish tls

echo '[*] Включаем запуск Docker после перезагрузки и таймер продления...' >&2
cat > /etc/systemd/system/srvx-sish-renew.service <<'SERVICE'
[Unit]
Description=Renew srvx sish IP certificate and reload HAProxy
Wants=network-online.target
After=network-online.target docker.service
Requires=docker.service
[Service]
Type=oneshot
ExecStart=/opt/sish/renew.sh
TimeoutStartSec=15min
SERVICE
cat > /etc/systemd/system/srvx-sish-renew.timer <<'TIMER'
[Unit]
Description=Check srvx sish IP certificate every six hours
[Timer]
OnCalendar=*-*-* 00,06,12,18:00:00
RandomizedDelaySec=15min
Persistent=true
[Install]
WantedBy=timers.target
TIMER
systemctl daemon-reload
systemctl enable docker
systemctl enable --now srvx-sish-renew.timer
bash "$payload/status.sh"
echo '[OK] Установка завершена; готовые SSH-команды находятся в /opt/sish/README.md.' >&2
