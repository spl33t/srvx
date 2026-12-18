param(
    [Parameter(Mandatory = $true)][string]$ProjectDir,
    [Parameter(Mandatory = $true)][string]$Server
)
$ErrorActionPreference = 'Stop'
$marker = Join-Path $ProjectDir '.srvx-ssh-setup'
$config = Join-Path $ProjectDir 'config.bat'
if (-not (Test-Path -LiteralPath $marker) -or -not (Test-Path -LiteralPath $config)) { return }
$mutex = [System.Threading.Mutex]::new($false, 'Local\srvx-ssh-import')
try {
    if (-not $mutex.WaitOne(5000)) { return }
    try {
        if (-not (Test-Path -LiteralPath $marker)) { return }
        $lines = [IO.File]::ReadAllLines($marker)
        if ($lines.Length -ne 2 -or $lines[0] -ne $Server -or $lines[1] -notmatch '^[a-fA-F0-9]{32}$') { return }
        $report = Join-Path (Join-Path $env:USERPROFILE 'Downloads') ('srvx-ssh-user-' + $lines[1] + '.txt')
        $content = [IO.File]::ReadAllText($config, [Text.Encoding]::UTF8)
        $configuredUser = [regex]::Matches($content, '(?im)^set[ \t]+"USER=([^"\r\n]*)"[ \t]*\r?$')
        if ($configuredUser.Count -eq 0) { throw 'USER property is missing from config.bat.' }
        if ($configuredUser[$configuredUser.Count - 1].Groups[1].Value) {
            Remove-Item -LiteralPath $marker -Force
            if (Test-Path -LiteralPath $report) { Remove-Item -LiteralPath $report -Force }
            return
        }
        if (-not (Test-Path -LiteralPath $report)) { return }
        $userName = [IO.File]::ReadAllText($report, [Text.Encoding]::ASCII).Trim()
        if ($userName -notmatch '^[A-Za-z0-9._-]{1,64}$') { return }
        & (Join-Path $PSScriptRoot '..\config\set_ssh_user.ps1') -Path $config -User $userName
        Write-Output $userName
        Remove-Item -LiteralPath $marker, $report -Force
    } finally {
        $mutex.ReleaseMutex()
    }
} finally {
    $mutex.Dispose()
}
