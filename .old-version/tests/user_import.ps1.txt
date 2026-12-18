# Verifies the Taildrop report -> CRLF config.bat path without network access.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$fixture = Join-Path $PSScriptRoot ('user-import-' + [guid]::NewGuid().ToString('N'))
$downloads = Join-Path $fixture 'Downloads'
$config = Join-Path $fixture 'config.bat'
$marker = Join-Path $fixture '.srvx-ssh-setup'
$reportId = [guid]::NewGuid().ToString('N')
$report = Join-Path $downloads ('srvx-ssh-user-' + $reportId + '.txt')
$server = '192.0.2.10'
$originalProfile = $env:USERPROFILE

New-Item -ItemType Directory -Path $downloads -Force | Out-Null
try {
    $env:USERPROFILE = $fixture
    [IO.File]::WriteAllText($config, "@echo off`r`nset `"SERVER=$server`"`r`nset `"USER=`"`r`n", (New-Object Text.UTF8Encoding $false))
    [IO.File]::WriteAllText($marker, ($server + "`n" + $reportId + "`n"), [Text.Encoding]::ASCII)
    [IO.File]::WriteAllText($report, "PC`n", [Text.Encoding]::ASCII)

    $imported = & (Join-Path $root 'shared\windows\import_ssh_user_from_taildrop.ps1') -ProjectDir $fixture -Server $server
    if ($imported -ne 'PC') { throw 'The report username was not returned.' }
    $updated = [IO.File]::ReadAllText($config, [Text.Encoding]::UTF8)
    if ($updated -notmatch '(?m)^set "USER=PC"\r?$') { throw 'USER was not written to the CRLF config.' }
    if ((Test-Path -LiteralPath $marker) -or (Test-Path -LiteralPath $report)) { throw 'The imported report was not consumed.' }

    [IO.File]::WriteAllText($marker, ($server + "`n" + $reportId + "`n"), [Text.Encoding]::ASCII)
    [IO.File]::WriteAllText($report, "Other`n", [Text.Encoding]::ASCII)
    $ignored = & (Join-Path $root 'shared\windows\import_ssh_user_from_taildrop.ps1') -ProjectDir $fixture -Server $server
    if ($ignored) { throw 'A populated USER was overwritten.' }
    $updated = [IO.File]::ReadAllText($config, [Text.Encoding]::UTF8)
    if ($updated -notmatch '(?m)^set "USER=PC"\r?$') { throw 'A populated USER changed.' }
    Write-Output 'USER import OK'
} finally {
    $env:USERPROFILE = $originalProfile
    foreach ($path in @($config, $marker, $report)) {
        if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Force }
    }
    if (Test-Path -LiteralPath $downloads) { Remove-Item -LiteralPath $downloads }
    if (Test-Path -LiteralPath $fixture) { Remove-Item -LiteralPath $fixture }
}
