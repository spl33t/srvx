@echo off
chcp 65001 >nul
REM @srvx id=windows-region
REM @srvx label=Регион и отпечаток Windows
REM @srvx aliases=region,set-region
REM @srvx desc=Смена региона, настройка сети и отпечатка Windows по SSH или WinRM
REM @srvx order=57
REM @srvx menu=1
REM @srvx default=0
REM @srvx needs_config=1
setlocal EnableExtensions DisableDelayedExpansion

call "%~dp0..\..\shared\resolve_root.bat"
if /i "%~1"=="--help" goto SHOW_HELP
if /i "%~1"=="-h" goto SHOW_HELP
if /i "%~1"=="/?" goto SHOW_HELP

call "%SRVX_ROOT%\shared\config\load_config.bat"
if errorlevel 1 (
    call :HOLD_IF_NEW_WINDOW
    endlocal & exit /b 1
)
if /i not "%SERVER_OS%"=="windows" (
    echo [ОШИБКА] Команда предназначена только для Windows-сервера ^(SERVER_OS=windows^).
    call :HOLD_IF_NEW_WINDOW
    endlocal & exit /b 1
)

powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" %*
set "EC=%ERRORLEVEL%"
call :HOLD_IF_NEW_WINDOW
endlocal & exit /b %EC%

:SHOW_HELP
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" --help
set "EC=%ERRORLEVEL%"
call :HOLD_IF_NEW_WINDOW
endlocal & exit /b %EC%

:HOLD_IF_NEW_WINDOW
setlocal EnableDelayedExpansion
set "CMDLINE=!CMDCMDLINE!"
echo(!CMDLINE!| findstr /i /c:" /c " >nul
if not errorlevel 1 (
    echo.
    pause
)
endlocal
exit /b 0
