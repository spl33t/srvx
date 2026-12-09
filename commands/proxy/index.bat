@echo off
REM @srvx id=proxy
REM @srvx label=HTTPS proxy / SSH tunnel
REM @srvx aliases=
REM @srvx desc=HTTPS proxy for a local app through a Windows/Linux server (proxy --help)
REM @srvx order=45
REM @srvx menu=1
REM @srvx default=0
REM @srvx needs_config=0
chcp 65001 >nul
setlocal EnableExtensions DisableDelayedExpansion
call "%~dp0..\..\shared\resolve_root.bat"
if "%~1"=="" goto HELP
for %%A in (%*) do if /i "%%~A"=="--help" goto HELP
if /i "%~1"=="-h" goto HELP
call "%SRVX_ROOT%\shared\config\load_config.bat"
if errorlevel 1 (
    endlocal & exit /b 1
)
call "%SRVX_ROOT%\shared\config\load_passwords.bat"
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" %*
set "EC=%ERRORLEVEL%"
endlocal & exit /b %EC%
:HELP
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" --help
endlocal & exit /b 0
