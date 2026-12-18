param(
    [Parameter(Mandatory = $true)][string]$Path,
    [string]$User = $env:SRVX_SETUP_SSH_USER,
    [switch]$ValidateOnly
)
$ErrorActionPreference = 'Stop'
if ($User -notmatch '^[A-Za-z0-9._\\-]{1,64}$') {
    throw 'SSH username contains unsupported characters.'
}
if ($ValidateOnly) { return }
$content = [IO.File]::ReadAllText($Path, [Text.Encoding]::UTF8)
$line = 'set "USER=' + $User + '"'
$pattern = '(?im)^set[ \t]+"USER=[^"\r\n]*"[ \t]*\r?$'
if (-not [regex]::IsMatch($content, $pattern)) { throw 'USER property is missing from config.bat.' }
$updated = [regex]::Replace($content, $pattern, $line)
[IO.File]::WriteAllText($Path, $updated, (New-Object Text.UTF8Encoding $false))
