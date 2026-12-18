param(
    [Parameter(Mandatory = $true)][string]$Path,
    [Parameter(Mandatory = $true)][string]$ScriptName,
    [string]$ReportTarget,
    [string]$ReportId
)
$ErrorActionPreference = 'Stop'
if ($ScriptName -notmatch '^setup_windows_access-[0-9]+\.ps1$') { throw 'Invalid setup script name.' }
if ($ReportTarget -and $ReportTarget -notmatch '^100(?:\.\d{1,3}){3}$') { throw 'Invalid report target.' }
if ($ReportId -and $ReportId -notmatch '^[a-fA-F0-9]{32}$') { throw 'Invalid report ID.' }

$lines = @(
    '@echo off',
    ('powershell.exe -NoExit -NoProfile -ExecutionPolicy Bypass -File "%~dp0' + $ScriptName + '" -LoginUser "%USERNAME%" -ReportTarget "' + $ReportTarget + '" -ReportId "' + $ReportId + '"'),
    'if errorlevel 1 echo [ERROR] Setup failed. Read the PowerShell output above.',
    'pause'
)
[IO.File]::WriteAllText($Path, ($lines -join "`r`n") + "`r`n", [Text.Encoding]::ASCII)
