# Структура srvx

`srvx.bat` — входная точка. Простая команда состоит из одного файла `commands/<имя>.bat`. Если ей нужны собственные файлы, они лежат в `commands/<имя>/`, а входной файл называется `index.bat`. Имена, описания и алиасы команд читаются из блока `REM @srvx` в начале входного файла.

```text
srvx.bat                              маршрутизация команд и справка
install.bat / uninstall.bat           интеграция srvx с Windows
commands/
  ssh.bat, ping.bat, ...              простые команды без собственных файлов
  init/
    index.bat                         мастер создания проекта
    write_config.ps1                  генерация config.bat
  rdp/
    index.bat                         подключение через mstsc
    save_credential.ps1               запись учётных данных RDP
  vscode/
    index.bat                         VS Code Remote-SSH
    open.ps1                          построение URI и запуск VS Code
    sync_config.ps1                   запись хоста в ~/.ssh/config
  proxy/
    index.bat                         HTTPS-прокси через Windows/Linux-сервер
    options.ps1                       разбор URL, выбор TLS и параметры HMR
    run.ps1                           установка службы и жизненный цикл SSH-туннеля
    remote/setup.sh                   отдельный Caddy и systemd-служба
    remote/manage.py                  маршруты, блокировка, проверка и откат Caddy
    remote/windows.ps1                установка задачи Windows, конфигурация и маршруты
  install-openssh/
    index.bat                         установка только OpenSSH
    prepare_rdp.ps1                   подготовка установки через RDP
  setup-windows-access/
    index.bat                         полная настройка доступа к Windows
    remote/setup.ps1                  общий удалённый скрипт; режим OpenSSHOnly
  windows-region/
    index.bat                         смена региона, сети и отпечатка Windows
    profiles.ps1                      пресеты регионов, DNS-провайдеры и валидация
    run.ps1                           CLI/мастер и запуск по SSH или WinRM
    remote/configure.ps1              удалённый скрипт настройки и аудита отпечатка
shared/                                файлы, используемые несколькими командами
  command_meta.ps1                    чтение описаний команд
  resolve_root.bat                    поиск папки srvx и проекта
  config/                              общая загрузка конфига и паролей
  ssh/                                 SSH-проверки и общие настройки
    windows_transport.ps1             общий SSH/SCP запуск файлов на Windows
  tailscale/peer.ps1                   выбор узла и проверка доступности
  windows/
    run_setup_via_winrm.ps1           общий запуск настройки через WinRM
    import_ssh_user_from_taildrop.ps1 импорт имени в config.bat
    ssh_user_report.ps1               подготовка и ожидание ответа Taildrop
```

`install-openssh` оставлен отдельной командой: он запускает `setup.ps1` с `-Mode OpenSSHOnly` и поддерживает доставку через SMB и буфер обмена. `setup-windows-access` запускает тот же скрипт в полном режиме, настраивая также Tailscale Unattended Mode, RDP и восстановление служб. `init` может вызвать полную настройку после создания конфига.

`ssh.bat --run-file` копирует скрипт на Windows через SCP, запускает его по SSH и удаляет временный файл. `setup-windows-access` использует этот режим, а `windows-region` вызывает тот же `windows_transport.ps1` напрямую для передачи параметров и чтения результата. Интерактивный SSH и Linux-команды продолжают работать через `ssh.bat`.

Данные конкретного сервера (`config.bat`, `password.txt`, `my_key`) находятся в папке проекта, из которой запускают `srvx`, и не входят в дерево исходников.

`proxy` использует общие функции SSH/SCP из `windows_transport.ps1` также для Linux: сами функции `Invoke-RemoteViaSsh` не зависят от удалённой ОС. Долгоживущий процесс SSH открывает обратный порт только на loopback сервера. Удалённый `manage.py hold` или `windows.ps1 -Action Hold` владеет маршрутом до закрытия stdin SSH-канала и удаляет его в `finally`. На Linux маршруты и конфигурация Caddy находятся в `/run/srvx-proxy`, сертификаты и CA — в `/var/lib/srvx-proxy`; на Windows все данные расположены в `%ProgramData%\srvx-proxy`, временные маршруты сбрасываются при смене загрузки ОС. Команды управления сериализованы через `flock` или эксклюзивный файловый дескриптор Windows, используют lease для владения URL и откатывают конфигурацию при ошибке reload. Локальные `.srvx/proxy*.json` содержат URL и параметры HMR действующих туннелей.
