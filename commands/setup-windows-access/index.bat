@echo off
REM @srvx id=setup-windows-access
REM @srvx label=Надёжный доступ к Windows
REM @srvx aliases=ensure-access
REM @srvx desc=Настроить RDP и SSH через SSH, WinRM или RDP
REM @srvx order=56
REM @srvx menu=1
REM @srvx default=0
REM @srvx needs_config=1
chcp 65001 >nul
setlocal EnableExtensions DisableDelayedExpansion

call "%~dp0..\..\shared\resolve_root.bat"
call "%SRVX_ROOT%\shared\config\load_config.bat"
if errorlevel 1 exit /b 1
if /i not "%SERVER_OS%"=="windows" (
    echo [ОШИБКА] Команда предназначена для Windows-сервера.
    exit /b 1
)
if not "%TAILSCALE%"=="1" (
    echo [ОШИБКА] Для передачи скрипта нужен TAILSCALE=1.
    exit /b 1
)

set "TS_EXE="
for /f "usebackq delims=" %%A in (`powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SRVX_ROOT%\shared\tailscale\peer.ps1" -Action exe`) do set "TS_EXE=%%A"
if not defined TS_EXE (
    echo [ОШИБКА] Не найден tailscale.exe.
    exit /b 1
)

set "SCRIPT=%~dp0remote\setup.ps1"
if not exist "%SCRIPT%" (
    echo [ОШИБКА] Не найден скрипт: %SCRIPT%
    exit /b 1
)

set "SSH_READY=0"
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SRVX_ROOT%\shared\ssh\probe_ssh.ps1" -Server "%SERVER%" -Port "%PORT%" >nul 2>&1
if not errorlevel 1 set "SSH_READY=1"
if "%SSH_READY%"=="1" (
    set "SRVX_SETUP_SSH_USER=%USER%"
    if not defined SRVX_SETUP_SSH_USER (
        echo OpenSSH отвечает на сервере. При входе администратора настройку можно выполнить автоматически.
        set /p "SRVX_SETUP_SSH_USER=SSH пользователь [Enter = настройка через RDP]: "
    )
)
if "%SSH_READY%"=="1" if defined SRVX_SETUP_SSH_USER (
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SRVX_ROOT%\shared\config\set_ssh_user.ps1" -Path "%CONFIG%" -ValidateOnly
    if errorlevel 1 (
        echo [ОШИБКА] Недопустимое имя SSH пользователя.
        exit /b 1
    )
    echo.
    echo Подключаемся по SSH. Если будет запрос пароля, введите пароль Windows-пользователя.
    call :RUN_SETUP_OVER_SSH
    if not errorlevel 1 (
        powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SRVX_ROOT%\shared\config\set_ssh_user.ps1" -Path "%CONFIG%"
        if errorlevel 1 exit /b 1
        echo [OK] Настройка выполнена по SSH. USER сохранён в config.bat.
        endlocal & exit /b 0
    )
    echo [!] Автоматическая настройка по SSH не завершилась. Проверяем WinRM.
)

echo Проверка удалённой настройки через WinRM...
set "SRVX_SETUP_SSH_USER="
set "WINRM_USER_FILE=%TEMP%\srvx-winrm-user-%RANDOM%%RANDOM%.txt"
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SRVX_ROOT%\shared\windows\run_setup_via_winrm.ps1" -Server "%SERVER%" -ScriptPath "%SCRIPT%" -UserResultFile "%WINRM_USER_FILE%"
if not errorlevel 1 (
    if exist "%WINRM_USER_FILE%" (
        for /f "usebackq delims=" %%A in ("%WINRM_USER_FILE%") do set "SRVX_SETUP_SSH_USER=%%A"
        del /F /Q "%WINRM_USER_FILE%" >nul 2>&1
    )
    if defined SRVX_SETUP_SSH_USER (
        powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SRVX_ROOT%\shared\config\set_ssh_user.ps1" -Path "%CONFIG%"
        if errorlevel 1 echo [!] Настройка завершена, но USER не сохранён. Укажите его в config.bat вручную.
    )
    echo [OK] Настройка выполнена через WinRM.
    endlocal & exit /b 0
)
if exist "%WINRM_USER_FILE%" del /F /Q "%WINRM_USER_FILE%" >nul 2>&1

set "REPORT_TARGET="
set "REPORT_ID="
for /f "usebackq tokens=1,* delims==" %%A in (`powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SRVX_ROOT%\shared\windows\ssh_user_report.ps1" -ProjectDir "%PROJECT_DIR%" -Server "%SERVER%" -KeyValue`) do (
    if /i "%%A"=="TARGET" set "REPORT_TARGET=%%B"
    if /i "%%A"=="ID" set "REPORT_ID=%%B"
)

set "TRANSFER=%TEMP%\setup_windows_access-%RANDOM%%RANDOM%.ps1"
copy /Y "%SCRIPT%" "%TRANSFER%" >nul
if errorlevel 1 (
    echo [ОШИБКА] Не удалось подготовить файл для Taildrop.
    exit /b 1
)
for %%F in ("%TRANSFER%") do set "REMOTE_FILE=%%~nxF"
set "LAUNCHER=%TRANSFER:.ps1=.cmd%"
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0make_launcher.ps1" -Path "%LAUNCHER%" -ScriptName "%REMOTE_FILE%" -ReportTarget "%REPORT_TARGET%" -ReportId "%REPORT_ID%"
if errorlevel 1 (
    del /F /Q "%TRANSFER%" >nul 2>&1
    echo [ОШИБКА] Не удалось подготовить запускатель скрипта.
    exit /b 1
)
for %%F in ("%LAUNCHER%") do set "REMOTE_LAUNCHER=%%~nxF"
"%TS_EXE%" file cp "%TRANSFER%" "%LAUNCHER%" "%SERVER%:"
set "TRANSFER_EC=%ERRORLEVEL%"
del /F /Q "%TRANSFER%" >nul 2>&1
del /F /Q "%LAUNCHER%" >nul 2>&1
if not "%TRANSFER_EC%"=="0" (
    echo [ОШИБКА] Taildrop не отправил скрипт. Локальный файл: %SCRIPT%
    exit /b 1
)
echo.
echo [OK] %REMOTE_FILE% и %REMOTE_LAUNCHER% отправлены в папку «Загрузки» удалённого Windows.
echo На удалённом компьютере запустите %REMOTE_LAUNCHER%. Окно с результатом останется открытым.
echo Если запускатель недоступен, откройте PowerShell и выполните:
echo   powershell.exe -NoExit -NoProfile -ExecutionPolicy Bypass -File "$env:USERPROFILE\Downloads\%REMOTE_FILE%" -LoginUser "$env:USERNAME" -ReportTarget "%REPORT_TARGET%" -ReportId "%REPORT_ID%"
if defined REPORT_TARGET echo После выполнения скрипт попробует отправить USER обратно через Taildrop и добавить его в config.bat.
if not defined REPORT_TARGET echo [!] Автоимпорт USER недоступен. Добавьте имя Windows-пользователя в config.bat вручную.
echo.
call "%SRVX_ROOT%\commands\rdp\index.bat"
set "EC=%ERRORLEVEL%"
if not "%EC%"=="0" (
    endlocal & exit /b %EC%
)
echo [!] Скрипт доставлен, но настройка завершится только после его запуска на удалённом компьютере.
endlocal & exit /b 2

:RUN_SETUP_OVER_SSH
call "%SRVX_ROOT%\commands\ssh.bat" --run-file "%SCRIPT%" --require-elevated
exit /b %ERRORLEVEL%
