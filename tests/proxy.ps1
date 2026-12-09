# Offline tests for proxy CLI, URLs and machine-readable connection details.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = Split-Path -Parent $PSScriptRoot
. (Join-Path $root 'commands\proxy\options.ps1')

function Assert($Condition, [string]$Message) { if (-not $Condition) { throw $Message } }
function Reject([scriptblock]$Operation) {
    $rejected = $false
    try { $null = & $Operation } catch { $rejected = $true }
    Assert $rejected 'An invalid argument was accepted.'
}
function Route([string[]]$Arguments, [string]$Server = '100.64.0.10') {
    New-ProxyRoute (Read-ProxyOptions $Arguments) $Server 25173
}

$route = Route @('--target', 'http://localhost:5173')
Assert ($route.url -eq 'https://100.64.0.10:8443' -and $route.tls -eq 'internal') 'Default private IP URL/TLS failed.'
$info = Get-ProxyConnectionInfo $route
Assert ($info.hmr.clientPort -eq 8443 -and $info.hmr.protocol -eq 'wss') 'HMR must use actual public port.'
$route = Route @('--target', 'http://localhost:5173', '--domain', 'web.dev.example.com')
Assert ($route.url -eq 'https://web.dev.example.com' -and $route.port -eq 443 -and $route.tls -eq 'public') 'Domain shorthand failed.'
$route = Route @('--target', 'https://localhost:5173', '--url', 'https://8.8.8.8:8444')
Assert ($route.ip -and $route.tls -eq 'public' -and $route.targetScheme -eq 'https') 'Public IP HTTPS failed.'
$again = Route @('--target', 'http://localhost:3000', '--url', 'https://8.8.8.8:8444')
Assert ($route.id -eq $again.id -and $route.lease -ne $again.lease) 'URL ownership must not depend on target and must use unique leases.'
$route = Route @('--target', 'http://[::1]:5173', '--url', 'https://[fd7a:115c:a1e0::10]:8444')
Assert ($route.host -eq 'fd7a:115c:a1e0::10' -and $route.targetHost -eq '::1' -and $route.tls -eq 'internal') 'IPv6 failed.'
$route = Route @('--target', 'http://localhost:5173', '--port', '8444')
Assert ($route.port -eq 8444) 'Port override failed.'
$route = Route @('--target', 'http://localhost:5173', '--domain', 'dev.example.com', '--tls', 'internal')
Assert ($route.tls -eq 'internal') 'Explicit internal CA failed.'
foreach ($hostName in @('localhost', 'dev.local', '10.0.0.1', '172.16.0.1', '192.168.1.1', '100.64.0.1', '100.127.255.254', '127.1.2.3', '::1', 'fe80::1', 'fd00::1', '::ffff:192.168.1.1')) {
    Assert (Test-ProxyPrivateHost $hostName) "Private host not recognized: $hostName"
}
foreach ($hostName in @('dev.example.com', '8.8.8.8', '100.63.255.255', '100.128.0.0', '2001:4860:4860::8888')) {
    Assert (-not (Test-ProxyPrivateHost $hostName)) "Public host misclassified: $hostName"
}
foreach ($bad in @(
    @('--target'), @('--target', '--url', 'https://a.com'), @('--typo', 'x'),
    @('--target', 'http://localhost:5173', '--target', 'http://localhost:3000'),
    @('setup', '--target', 'http://localhost:5173'), @('--port', '0'), @('--port', '65536'),
    @('--tls', 'insecure'), @('--url', 'https://a.com', '--domain', 'a.com')
)) { Reject { Read-ProxyOptions $bad } }
foreach ($bad in @('http://a.com', 'https://user:pass@a.com', 'https://a.com/path', 'https://a.com/?x=1', 'https://a.com/#x', 'https://a.com:0', 'https://a.com:20191')) {
    Reject { Route @('--target', 'http://localhost:5173', '--url', $bad) }
}
foreach ($bad in @('ftp://localhost:5173', 'localhost:5173', 'http://localhost:5173/path', 'http://user:pass@localhost:5173')) {
    Reject { Route @('--target', $bad) }
}
Reject { Route @('--target', 'http://localhost:5173', '--tls', 'public') }
Reject { Route @('--domain', 'dev.example.com') }

# Exercise the real .bat router in a directory with spaces and no config.
$fixture = Join-Path $env:TEMP ('srvx proxy cli ' + [guid]::NewGuid().ToString('N'))
$previousProject = $env:PROJECT_DIR
$previousServerOs = $env:SERVER_OS
try {
    $null = New-Item -ItemType Directory -Path $fixture
    $env:PROJECT_DIR = $fixture
    $help = & cmd.exe /c ('"' + (Join-Path $root 'srvx.bat') + '" proxy --help')
    Assert ($LASTEXITCODE -eq 0 -and ($help -join "`n") -match '--target') 'Config-free CLI help failed.'
    $config = Join-Path $fixture 'config.bat'
    [IO.File]::WriteAllText($config, "@echo off`r`nset `"SERVER=100.64.0.10`"`r`nset `"USER=test`"`r`nset `"SERVER_OS=linux`"`r`n", [Text.Encoding]::ASCII)
    $result = & cmd.exe /c ('"' + (Join-Path $root 'srvx.bat') + '" proxy --target http://localhost:5173 --port 8444 --dry-run --json')
    Assert ($LASTEXITCODE -eq 0) 'CLI dry-run failed.'
    $parsed = ($result -join "`n") | ConvertFrom-Json
    Assert ($parsed.url -eq 'https://100.64.0.10:8444' -and $parsed.hmr.clientPort -eq 8444) 'CLI JSON/dry-run failed.'
    Assert (-not (Test-Path -LiteralPath (Join-Path $fixture '.srvx'))) 'Dry-run wrote runtime state.'
    [IO.File]::WriteAllText($config, "@echo off`r`nset `"SERVER=100.64.0.10`"`r`nset `"USER=admin`"`r`nset `"SERVER_OS=windows`"`r`n", [Text.Encoding]::ASCII)
    $result = & cmd.exe /c ('"' + (Join-Path $root 'srvx.bat') + '" proxy --target http://localhost:5173 --dry-run --json')
    Assert ($LASTEXITCODE -eq 0) 'Windows server CLI dry-run failed.'
    $parsed = ($result -join "`n") | ConvertFrom-Json
    Assert ($parsed.url -eq 'https://100.64.0.10:8443') 'Windows server must use the same URL convention.'
    $menu = & (Join-Path $root 'shared\command_meta.ps1') -Root $root -Action menu
    Assert (($menu -join "`n") -match '\tproxy\t') 'Windows SSH menu must include proxy.'
    Remove-Item -LiteralPath $config -Force
} finally {
    $env:PROJECT_DIR = $previousProject
    $env:SERVER_OS = $previousServerOs
    if (Test-Path -LiteralPath (Join-Path $fixture 'config.bat')) { Remove-Item -LiteralPath (Join-Path $fixture 'config.bat') -Force }
    if (Test-Path -LiteralPath $fixture) { Remove-Item -LiteralPath $fixture }
}
Write-Output 'Proxy CLI tests OK'
