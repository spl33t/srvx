# srvx

[Русский](#русский) · [English](#english)

[Структура проекта / Project layout](ARCHITECTURE.md)

## Русский

**srvx** — набор команд для подключения из Windows к Linux- и Windows-серверам, в том числе через Tailscale. Для Windows он открывает удалённый рабочий стол через RDP (`mstsc`); для Linux доступны SSH, VS Code, SFTP и рабочий стол LXQt через браузер. Настройки хранятся отдельно в каждой папке проекта.

### Требования

- Windows с `cmd.exe` и Windows PowerShell.
- Windows OpenSSH (`ssh.exe`) для SSH-подключений.
- Windows Remote Desktop (`mstsc.exe`) для RDP-подключений.
- Для автоматической настройки OpenSSH на Windows-сервере: включённый WinRM и учётная запись администратора. Если WinRM недоступен, srvx создаст установочный скрипт, файл запуска и инструкцию. При доступе к административной папке `C$` он скопирует файлы на общий рабочий стол удалённого компьютера; иначе попробует Taildrop, который доставляет файлы в «Загрузки» и должен быть разрешён для узла. Если оба способа недоступны, файлы можно вставить через RDP (`Ctrl+V`). Файл запуска запросит права администратора. При установке через RDP удалённый скрипт попробует отправить имя Windows-пользователя обратно через Taildrop; srvx автоматически добавит его в локальный `config.bat` после получения. Если ожидание закончилось, имя будет импортировано при следующем запуске srvx. Если обратная отправка недоступна, `USER` нужно указать вручную. Если передача файлов в RDP отключена, текст скрипта также показан в консоли.
- Для WinRM по Tailscale IP может понадобиться настроенный HTTPS WinRM или добавление IP в `TrustedHosts` на клиенте. Сценарий установки не меняет `TrustedHosts` автоматически.
- VS Code с расширением Remote - SSH для команды `vscode` и WinSCP для команды `winscp`. Скрипты предлагают установить недостающие приложения; для автоматической установки нужен `winget`.
- Для установки LXQt на сервере: Ubuntu, пользователь с правами `sudo` или `root` и доступ по SSH.

### Установка и первый запуск

1. Скачайте репозиторий или клонируйте его в постоянную папку.
2. Запустите `install.bat`. Он добавит эту папку в пользовательский `PATH` и пункт `srvx` в контекстное меню Проводника. После установки откройте новый терминал.
3. Перейдите в папку проекта, для которого нужен сервер, и выполните:

   ```bat
   srvx init
   ```

4. Если клиент Tailscale запущен и выполнен вход, выберите узел Windows или Linux из списка. Иначе введите адрес и тип ОС сервера вручную. Для Windows мастер создаст конфигурацию RDP без обязательного SSH-пользователя и порта; затем предложит настроить удалённый доступ. При наличии OpenSSH можно ввести имя администратора: srvx попробует выполнить настройку по SSH и сохранит `USER` после успеха. Если административного SSH нет, srvx проверит WinRM. Когда оба канала недоступны, скрипт будет доставлен через Taildrop для однократного запуска через RDP. Для Linux укажите SSH-порт, пользователя и настройку `sudo`; при необходимости добавьте ключ `my_key` или пароль в `password.txt`, затем запустите `srvx ssh`. При выборе узла Tailscale мастер также проверяет приветствие OpenSSH: для Windows на порту 22, для Linux на указанном SSH-порту. Проверка не подтверждает возможность входа. Проверить доступность можно командой `srvx ping`.

Если добавлять `PATH` и контекстное меню не нужно, вызывайте `srvx.bat` по полному пути из папки проекта.

### Команды

Запускайте команды **из папки проекта**: именно там `srvx` ищет `config.bat` и связанные файлы.

| Команда | Назначение |
| --- | --- |
| `srvx` или `srvx menu` | Интерактивное меню |
| `srvx help` | Список команд и справка |
| `srvx init` | Создать конфигурацию текущей папки |
| `srvx rdp` или `srvx mstsc` | Открыть Windows-сервер через удалённый рабочий стол |
| `srvx install-openssh` или `srvx setup-ssh` | Настроить OpenSSH на Windows через WinRM или RDP |
| `srvx setup-windows-access` или `srvx ensure-access` | Настроить Windows по SSH либо подготовить запуск через RDP |
| `srvx windows-region` или `srvx region` / `set-region` | Смена региона (в т.ч. `--auto` по GeoIP), настройка сети и отпечатка Windows (SSH/WinRM) |
| `srvx ssh` | Открыть SSH-терминал |
| `srvx ssh --exec "hostname"` | Выполнить команду на сервере |
| `srvx vscode [путь]` или `srvx code [путь]` | Открыть удалённую папку в VS Code; без пути предложит выбрать папку |
| `srvx vscode --update` | Обновить расширение Remote - SSH |
| `srvx winscp` или `srvx sftp` | Открыть SFTP в WinSCP |
| `srvx ping` | Проверить SSH/TCP или порт RDP 3389 |
| `srvx proxy setup` | Установить HTTPS-прокси на Windows/Linux-сервере |
| `srvx proxy --target http://localhost:5173` | Открыть локальное приложение через HTTPS и SSH-туннель |
| `srvx lxqt` или `srvx desktop` | Открыть LXQt/noVNC в браузере |
| `srvx install-lxqt` | Установить LXQt, TigerVNC и noVNC на Ubuntu-сервере |

`srvx region` настраивает системную локаль, текущую учётную запись, экран входа и новые учётные записи. Уже существующие другие профили Windows и собственные настройки приложений не меняются автоматически. `srvx region --check` показывает проверенную область и компоненты языка; пакет интерфейса и компонент ввода проверяются отдельно.

### HTTPS-прокси для локального приложения

Прокси использует **Windows- или Linux-сервер из `config.bat`** как входную точку, а приложение работает на Windows-компьютере, где запущена команда. Нужен SSH с разрешённым remote forwarding. Для Linux требуются systemd (рекомендуются Debian/Ubuntu), `root` или `AUTO_SUDO=1` с доступом к sudo; для Windows — OpenSSH и административная SSH-сессия (`USER` в конфигурации).

```bat
srvx proxy setup
srvx proxy --target http://localhost:5173
```

`setup` устанавливает отдельный Caddy: на Linux — службу `srvx-proxy.service`, на Windows — задачу `srvx-proxy` с запуском от SYSTEM при старте ОС и перезапуском после сбоя. На Linux при необходимости устанавливаются `python3`, `curl` и CA-сертификаты через `apt`; на Windows используются штатный PowerShell и скачанный `caddy.exe`, без WSL и Python. Повторный запуск сохраняет сертификаты и активные маршруты. Каждая команда `proxy --target` создаёт обратный SSH-туннель с портом на loopback сервера и регистрирует маршрут; при завершении SSH-сессии маршрут удаляется. Caddy остаётся запущенным, данные CA и сертификатов сохраняются, временные маршруты очищаются при перезагрузке сервера. `GatewayPorts` должен быть `no` или `clientspecified`.

Домен необязателен. Без параметров адреса команда использует `https://<SERVER>:8443`. Можно указать полный URL, домен или другой порт для второго приложения:

```bat
srvx proxy --target http://localhost:5173 --url https://203.0.113.10:8443
srvx proxy --target http://localhost:3000 --port 8444
srvx proxy --target http://localhost:5173 --domain web.dev.example.com
```

Замените пример IP своим адресом. Если `SERVER` — адрес Tailscale для SSH, укажите публичный IP отдельно через `--url`. `--domain` использует порт `443`; `--port` меняет порт, а с полным `--url` порт задаётся внутри URL. Занятый маршрут не перехватывается: остановите предыдущую команду или выберите другой URL.

Режим `--tls auto` выбирает публичный ACME-сертификат для публичного IP/домена и собственную CA для частного IP, localhost и локальных имён. Доступны явные `--tls public` и `--tls internal`. Для публичного IP Caddy использует профиль Let's Encrypt `shortlived` и автоматически продлевает сертификат. См. [сертификаты Let's Encrypt на IP](https://letsencrypt.org/2026/01/15/6day-and-ip-general-availability/) и [настройку ACME в Caddy](https://caddyserver.com/docs/caddyfile/directives/tls#acme).

Откройте выбранный HTTPS-порт в брандмауэре/NAT. Для выдачи **и продления публичного сертификата** сервер должен быть доступен извне также по TCP `80` (HTTP-01) либо `443` (TLS-ALPN-01), даже если ссылка содержит `:8443`. Для домена DNS должен вести на этот сервер. Порты и службы других прокси должны быть согласованы: srvx не меняет чужую конфигурацию Caddy/nginx и не открывает брандмауэр автоматически. Служебные порты `20191` и `20192` слушают только loopback. Установка маршрута не означает, что ACME уже выпустил сертификат. Диагностика на Linux: `journalctl -u srvx-proxy -f`; на Windows: `%ProgramData%\srvx-proxy\caddy.stderr.log` и состояние задачи `srvx-proxy`.

Для собственной CA корневой сертификат сохраняется в `.srvx/proxy-ca.crt`. Установите его в доверенные корневые сертификаты на каждом клиентском устройстве, прежде чем открывать ссылку; иначе браузер покажет ошибку доверия. srvx не меняет хранилище доверия автоматически.

Команда выводит `PUBLIC_URL=https://...`; `--json` выводит объект с `url`, `target`, `tls` и `hmr`. Те же данные сохраняются в `.srvx/proxy.json` и в отдельном `.srvx/proxy-<id>.json` для каждого URL. Файлы состояния удаляются при остановке соответствующего туннеля. Для Vite используйте `server.hmr` из поля `hmr`: там указаны `protocol: "wss"`, фактический `host` и `clientPort`, включая нестандартный порт. WebSocket проксируется автоматически; HTTP Host передаётся как адрес `--target`, чтобы dev-сервер видел свой локальный адрес. Допустим HTTP(S) origin без пути, query и credentials; для HTTPS upstream сертификат проверяется на сервере. `--dry-run` показывает параметры без SSH и записи состояния. Справка: `srvx proxy --help`.

### Конфигурация и доступ

`config.bat` создаётся в текущей папке. `srvx init` записывает все поддерживаемые настройки с текущими значениями по умолчанию и комментариями; порядок строк одинаковый для Windows и Linux. При повторном `init` для того же сервера сохраняются `USER` и `RDP_USER`. Основные параметры:

```bat
@echo off
set "SERVER=example.com"
set "PORT=22"
set "USER=deploy"
set "SERVER_OS=linux"
set "TAILSCALE=0"
set "SSH_KEY=%~dp0my_key"
set "PASSWORD_FILE=%~dp0password.txt"
set "AUTO_SUDO=1"
set "SERVER_ALIVE_INTERVAL=15"
set "SERVER_ALIVE_COUNT_MAX=20"
```

Для Windows через Tailscale достаточно:

```bat
set "SERVER=100.64.0.42"
set "SERVER_OS=windows"
set "TAILSCALE=1"
```

`SERVER` обязателен. `SERVER_OS=windows` открывает `srvx rdp` через `mstsc /v:<SERVER>` без обязательного `USER`, `PORT` и SSH-ключа; без RDP-пароля в `password.txt` учётные данные запрашивает Windows. `SERVER_OS=linux` использует SSH: нужен `USER`, порт по умолчанию — `22`. Для старых конфигураций без `SERVER_OS` применяется Linux. На Linux `AUTO_SUDO=1` пытается перейти в `sudo`; задайте `0`, чтобы остаться обычным пользователем. При выборе узла Tailscale ставится `TAILSCALE=1`: Windows-узел сохраняется по Tailscale IPv4, Linux — по MagicDNS-имени или IP. Перед подключением srvx проверяет, что клиент Tailscale запущен, а узел online. Для RDP на Windows-сервере должен быть включён удалённый рабочий стол. Чтобы в том же проекте использовать `srvx ssh`, `srvx vscode` и `srvx winscp`, включите OpenSSH Server/SFTP на сервере и добавьте `set "USER=имя_пользователя"` в `config.bat`; `PORT=22` можно не указывать. При SSH используется ключ `my_key` или пароль из `password.txt`:

```text
SSH=ssh_password
SUDO=sudo_password
RDP_PASSWORD=windows_account_password
```

Для автоматического входа RDP укажите пароль в `SSH` или `RDP_PASSWORD` в `password.txt` и `USER` в `config.bat`; если имя для RDP отличается, задайте `RDP_USER` в `config.bat`. Перед запуском `mstsc` srvx сохранит пароль для адреса `SERVER` в Windows Credential Manager. Если `RDP_PASSWORD` не заполнен и логин RDP совпадает с `USER`, используется пароль из `SSH`. Одна строка без ключа также подходит для RDP.

Не публикуйте `config.bat`, `password.txt`, `my_key` и созданный WinSCP-файл `my_key.ppk`, если они содержат адреса, учётные данные или ключи. `srvx vscode` добавляет запись для проекта в `%USERPROFILE%\.ssh\config`.

Для Windows `srvx ssh --run-file <script.ps1>` копирует скрипт по SCP, запускает его и удаляет временный файл. Параметр `--check-only` передаёт скрипту `-CheckOnly`, если тот поддерживает режим проверки.

Для `srvx install-lxqt` понадобятся отдельные пароли VNC и HTTPS: установщик запросит их перед запуском. После установки `srvx lxqt` открывает `https://<сервер>:6080/vnc.html`.

### Доступ к Windows после перезагрузки

Из папки проекта запустите `srvx setup-windows-access` либо согласитесь на настройку в `srvx init`. Если OpenSSH отвечает, команда попросит имя SSH-пользователя, когда `USER` пуст, и попробует выполнить [setup.ps1](commands/setup-windows-access/remote/setup.ps1) через административную SSH-сессию. Пароль вводится в запросе SSH. При неудаче srvx проверит WinRM и запросит учётные данные администратора, если тот доступен. Если оба способа не сработали, команда отправит скрипт и файл запуска `.cmd` через Taildrop в «Загрузки» Windows-компьютера и откроет RDP. Там запустите полученный `.cmd` и подтвердите UAC: окно с результатом останется открытым. Скрипт включит Tailscale Unattended Mode, RDP и OpenSSH, автозапуск и восстановление их служб, правила брандмауэра для адресов Tailscale, проверку служб каждые 5 минут, запрет сна (включая закрытие крышки) при питании от сети, отключит Fast Startup и энергосбережение сетевых адаптеров, а также запретит принудительную перезагрузку Windows Update при активном пользователе. Повторный запуск безопасен; для просмотра состояния без изменений используйте `-CheckOnly`.

При запуске через RDP используйте полную команду, показанную srvx: она передаёт параметры для обратной отправки имени пользователя. После выполнения скрипта srvx добавит `USER` в `config.bat` через Taildrop; если обратная отправка недоступна, укажите `USER` вручную.

Когда требуется запуск через RDP, команды `setup-windows-access` и `install-openssh` возвращают код `2`: настройка ещё не выполнена, пока вы не запустите скрипт на удалённом компьютере. Если OpenSSH потребует перезагрузку, повторите запуск скрипта после неё.

После настройки перезагрузите Windows и проверьте подключение **до входа в учётную запись**. Сбой питания без автоматического включения в BIOS/UEFI, отсутствие сети и истечение ключа Tailscale не устраняются настройками Windows. Для постоянно доступного узла проверьте [срок действия ключа в Tailscale](https://tailscale.com/docs/how-to/run-unattended#manage-key-expiry).

### Удаление

Запустите `uninstall.bat`, чтобы убрать путь `srvx` из пользовательского `PATH` и его пункт контекстного меню. Затем откройте новый терминал. Файлы проекта удаляйте отдельно.

## English

**srvx** is a Windows command-line tool for connecting to Linux and Windows servers, including over Tailscale. For Windows it opens Remote Desktop via RDP (`mstsc`); for Linux it supports SSH, VS Code, SFTP, and LXQt in the browser. Each project directory has its own connection settings.

### Requirements

- Windows with `cmd.exe` and Windows PowerShell.
- Windows OpenSSH (`ssh.exe`) for SSH connections.
- Windows Remote Desktop (`mstsc.exe`) for RDP connections.
- For automatic OpenSSH setup on a Windows server: WinRM and administrator credentials. If WinRM is unavailable, srvx creates a setup script, launcher, and instructions. If the administrative `C$` share is accessible, it copies the files to the remote Public Desktop. Otherwise, it tries Taildrop, which sends files to the remote PC's Downloads folder and must be enabled for the peer. If both methods are unavailable, paste the files over RDP (`Ctrl+V`). The launcher requests administrator privileges. When installing over RDP, the remote script tries to send the Windows username back through Taildrop; srvx adds it to the local `config.bat` when it arrives. If the wait has ended, the next srvx command imports it. If the reverse transfer fails, set `USER` manually. If RDP file transfer is disabled, the script text is also printed in the console.
- WinRM over a Tailscale IP may require configured WinRM HTTPS or adding the IP to the client's `TrustedHosts`. The setup does not change `TrustedHosts` automatically.
- VS Code with Remote - SSH for `vscode`, and WinSCP for `winscp`. The scripts offer to install missing applications; automatic installation requires `winget`.
- To install LXQt on the server: Ubuntu, an SSH connection, and a user with `sudo` or `root` access.

### Install and get started

1. Download or clone the repository into a permanent directory.
2. Run `install.bat`. It adds that directory to your user `PATH` and adds an `srvx` entry to the File Explorer context menu. Open a new terminal afterward.
3. Change to the directory of the project you want to connect from, then run:

   ```bat
   srvx init
   ```

4. If the Tailscale client is running and logged in, pick a Windows or Linux node from the list. Otherwise enter the server address and OS manually. For Windows, the wizard configures RDP without requiring an SSH user or port, then offers to set up remote access. If OpenSSH is available, enter an administrator username to attempt setup over SSH; srvx saves `USER` after success. If administrative SSH is unavailable, srvx checks WinRM. If neither works, it delivers the script through Taildrop for one run over RDP. For Linux, enter the SSH port, user, and `sudo` setting; optionally add a key in `my_key` or a password in `password.txt`, then run `srvx ssh`. For a selected Tailscale node, the wizard also checks the OpenSSH banner: port 22 on Windows, or the chosen SSH port on Linux. This does not verify login. Use `srvx ping` to check reachability.

You can call `srvx.bat` by its full path from the project directory if you do not want to install the `PATH` and context menu entries.

### Commands

Run commands **from the project directory**. That is where `srvx` reads `config.bat` and related files.

| Command | Purpose |
| --- | --- |
| `srvx` or `srvx menu` | Interactive menu |
| `srvx help` | List commands and show help |
| `srvx init` | Create configuration in the current directory |
| `srvx rdp` or `srvx mstsc` | Open a Windows server in Remote Desktop |
| `srvx install-openssh` or `srvx setup-ssh` | Set up OpenSSH on Windows through WinRM or RDP |
| `srvx setup-windows-access` or `srvx ensure-access` | Configure Windows over SSH or prepare setup over RDP |
| `srvx windows-region` or `srvx region` / `set-region` | Switch Windows region (including `--auto` by GeoIP) and align network hygiene and fingerprint (SSH/WinRM) |
| `srvx ssh` | Open an SSH terminal |
| `srvx ssh --exec "hostname"` | Run a command on the server |
| `srvx vscode [path]` or `srvx code [path]` | Open a remote folder in VS Code; prompts for a folder when omitted |
| `srvx vscode --update` | Update the Remote - SSH extension |
| `srvx winscp` or `srvx sftp` | Open SFTP in WinSCP |
| `srvx ping` | Check SSH/TCP or RDP port 3389 |
| `srvx proxy setup` | Install the HTTPS proxy on a Windows/Linux server |
| `srvx proxy --target http://localhost:5173` | Expose a local app through HTTPS and an SSH tunnel |
| `srvx lxqt` or `srvx desktop` | Open LXQt/noVNC in a browser |
| `srvx install-lxqt` | Install LXQt, TigerVNC, and noVNC on an Ubuntu server |

`srvx region` configures the system locale, current account, sign-in screen, and new accounts. Other existing Windows profiles and application-specific settings are not changed automatically. `srvx region --check` reports its audit scope and language components; display language packs and input support are checked separately.

### HTTPS proxy for a local app

The app runs on the Windows computer executing srvx; the **Windows or Linux server in `config.bat`** is the HTTPS entry point. Requires SSH with remote forwarding. Linux needs systemd (Debian/Ubuntu recommended) and root or `AUTO_SUDO=1` with sudo access. Windows needs OpenSSH, `USER` in the configuration, and an administrative SSH session. SSH `GatewayPorts` must be `no` or `clientspecified`.

```bat
srvx proxy setup
srvx proxy --target http://localhost:5173
srvx proxy --target http://localhost:5173 --url https://203.0.113.10:8443
srvx proxy --target http://localhost:3000 --port 8444
srvx proxy --target http://localhost:5173 --domain web.dev.example.com
```

Replace the example IP with your server's address. `setup` installs dedicated Caddy: a `srvx-proxy.service` systemd service on Linux, or an `srvx-proxy` scheduled task running as SYSTEM at startup with failure recovery on Windows. Missing Python 3, curl and CA certificates are installed through apt on Linux when available. Windows uses native PowerShell and `caddy.exe`, without WSL or Python. Repeat setup preserves certificates and existing routes. A running command owns its URL and a loopback SSH reverse forward. Closing the SSH session removes the route; Caddy and certificate storage remain. Transient routes do not survive a server reboot.

Domains are optional. The default is `https://<SERVER>:8443`; `--domain` selects port 443, `--port` overrides it, and `--url` specifies the full origin including port. If SSH uses a Tailscale address, pass the public address separately with `--url`. Multiple apps can use different ports. Existing URL ownership is never replaced.

`--tls auto` selects public ACME for public IPs/domains and Caddy's internal CA for private/local addresses. Override with `--tls public` or `--tls internal`. Public IP certificates use Let's Encrypt's `shortlived` profile with renewal handled by Caddy; see [Let's Encrypt IP certificates](https://letsencrypt.org/2026/01/15/6day-and-ip-general-availability/) and [Caddy ACME configuration](https://caddyserver.com/docs/caddyfile/directives/tls#acme).

Allow the URL's HTTPS port through the firewall/NAT. Public certificate issuance **and renewal** also need inbound TCP 80 (HTTP-01) or 443 (TLS-ALPN-01), even for URLs on port 8443. Domain DNS must point to the server. Coordinate occupied ports with other proxies; srvx does not edit their configurations or open firewall rules. Its administration/health ports 20191/20192 bind only to loopback. Certificate issuance continues asynchronously after route registration; check `journalctl -u srvx-proxy -f` on Linux, or `%ProgramData%\srvx-proxy\caddy.stderr.log` and the `srvx-proxy` task on Windows. For internal TLS, install `.srvx/proxy-ca.crt` in each client's trusted root store; srvx does not install trust automatically.

The command prints `PUBLIC_URL=https://...`, or JSON with `--json`. Connection details (`url`, `target`, `tls`, `hmr`) are saved to `.srvx/proxy.json` and one `.srvx/proxy-<id>.json` per URL while the tunnel runs. Vite's `server.hmr` can use the `hmr` object directly: `wss`, the actual host, and `clientPort`. WebSocket upgrades work automatically; upstream HTTP Host is rewritten to the local target's authority. Targets must be HTTP(S) origins without paths, queries or credentials; HTTPS upstream certificates are verified by the server. `--dry-run` shows details without SSH or runtime state writes. Run `srvx proxy --help` for options.

### Configuration and credentials

`config.bat` lives in the current project directory. `srvx init` writes every supported setting with its current default and a comment, in the same order for Windows and Linux. Re-running `init` for the same server preserves `USER` and `RDP_USER`. Its main settings are:

```bat
@echo off
set "SERVER=example.com"
set "PORT=22"
set "USER=deploy"
set "SERVER_OS=linux"
set "TAILSCALE=0"
set "SSH_KEY=%~dp0my_key"
set "PASSWORD_FILE=%~dp0password.txt"
set "AUTO_SUDO=1"
set "SERVER_ALIVE_INTERVAL=15"
set "SERVER_ALIVE_COUNT_MAX=20"
```

For Windows over Tailscale, this is sufficient:

```bat
set "SERVER=100.64.0.42"
set "SERVER_OS=windows"
set "TAILSCALE=1"
```

`SERVER` is required. `SERVER_OS=windows` opens `srvx rdp` through `mstsc /v:<SERVER>` without requiring `USER`, `PORT`, or an SSH key; Windows prompts for credentials unless an RDP password is configured in `password.txt`. `SERVER_OS=linux` uses SSH: `USER` is required and port `22` is the default. Older configs without `SERVER_OS` default to Linux. On Linux, `AUTO_SUDO=1` attempts to enter `sudo`; set it to `0` to stay as the regular user. Selecting a Tailscale node sets `TAILSCALE=1`: a Windows node uses its Tailscale IPv4, while a Linux node uses its MagicDNS name or IP. Before connecting, srvx checks that the Tailscale client is running and the node is online. Remote Desktop must be enabled on the Windows server. To use `srvx ssh`, `srvx vscode`, and `srvx winscp` in the same project, enable OpenSSH Server/SFTP and add `set "USER=username"` to `config.bat`; port `22` is the default. SSH uses `my_key` or a password from `password.txt`:

```text
SSH=ssh_password
SUDO=sudo_password
RDP_PASSWORD=windows_account_password
```

For automatic RDP sign-in, put the password in `SSH` or `RDP_PASSWORD` in `password.txt` and set `USER` in `config.bat`. Use `RDP_USER` in `config.bat` if the RDP login differs. Before launching `mstsc`, srvx saves the password for `SERVER` in Windows Credential Manager. If `RDP_PASSWORD` is unset and the RDP login matches `USER`, srvx uses the `SSH` password. A single unlabelled line also works for RDP.

Keep `config.bat`, `password.txt`, `my_key`, and the generated WinSCP key `my_key.ppk` out of public repositories if they contain server details, credentials, or private keys. `srvx vscode` adds a project entry to `%USERPROFILE%\.ssh\config`.

For Windows, `srvx ssh --run-file <script.ps1>` copies the script through SCP, runs it, and removes the temporary file. `--check-only` passes `-CheckOnly` to scripts that support an audit mode.

`srvx install-lxqt` prompts for separate VNC and HTTPS passwords before installing. After installation, `srvx lxqt` opens `https://<server>:6080/vnc.html`.

### Windows access after a reboot

Run `srvx setup-windows-access` from the project directory or accept setup during `srvx init`. If OpenSSH responds, the command asks for an SSH username when `USER` is empty and attempts to run [setup.ps1](commands/setup-windows-access/remote/setup.ps1) in an administrative SSH session. SSH prompts for the account password. If that fails, srvx checks WinRM and requests administrator credentials if available. If neither method works, srvx sends the script and a `.cmd` launcher to the Windows PC's Downloads folder through Taildrop and opens RDP. Run the launcher there and approve UAC; the result remains visible in the PowerShell window. The script enables Tailscale Unattended Mode, RDP and OpenSSH, automatic service startup and recovery, firewall rules scoped to Tailscale addresses, a five-minute service watchdog, disables sleep (including lid close) on AC power, disables Fast Startup and network adapter power saving, and blocks Windows Update forced reboots while a user is logged in. It is safe to run again; `-CheckOnly` reports status without changing settings.

When running over RDP, use the complete command printed by srvx: it includes the parameters for sending the username back. After setup, srvx adds `USER` to `config.bat` through Taildrop. If the return transfer is unavailable, set `USER` manually.

When setup requires an RDP session, `setup-windows-access` and `install-openssh` return exit code `2`: setup remains pending until you run the script on the remote PC. If OpenSSH requires a reboot, run the script again after rebooting.

After setup, reboot and test connectivity **before signing in**. Windows settings cannot recover from a power outage without BIOS/UEFI automatic power-on, a missing network, or an expired Tailscale node key. Check [Tailscale key expiry](https://tailscale.com/docs/how-to/run-unattended#manage-key-expiry) for unattended devices.

### Uninstall

Run `uninstall.bat` to remove the `srvx` user `PATH` entry and File Explorer context menu item. Open a new terminal afterward. Remove project files separately.
