param([string]$ConfigOutputPath = '')
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = Split-Path -Parent $PSScriptRoot
. (Join-Path $root 'commands\proxy\options.ps1')
. (Join-Path $root 'commands\proxy\remote\windows.ps1') -FunctionsOnly
function Assert($Condition, [string]$Message) { if (-not $Condition) { throw $Message } }
function Reject([scriptblock]$Operation) {
    $rejected = $false
    try { $null = & $Operation } catch { $rejected = $true }
    Assert $rejected 'An invalid operation was accepted.'
}
function New-TestRoute([string]$Url = 'https://127.0.0.1:28443') {
    $options = Read-ProxyOptions @('--target', 'http://localhost:5173', '--url', $Url)
    return [pscustomobject](New-ProxyRoute $options 'unused' 25173)
}
$route = New-TestRoute
$config = New-WindowsProxyConfig @($route)
Assert ($config.apps.http.servers['proxy-28443'].tls_connection_policies[0].default_sni -eq '127.0.0.1') 'IP without SNI needs an explicit certificate host.'
Assert ($config.apps.pki.certificate_authorities.local.install_trust -eq $false) 'CA trust must not be installed automatically.'
$public = New-TestRoute 'https://8.8.8.8:28446'
$publicConfig = New-WindowsProxyConfig @($public)
Assert ($publicConfig.apps.tls.automation.policies[0].issuers[0].profile -eq 'shortlived') 'Public IP needs shortlived profile.'
$second = New-TestRoute 'https://127.0.0.1:28444'
$second.targetScheme = 'https'
$both = New-WindowsProxyConfig @($route, $second)
Assert ($both.apps.http.servers.Count -eq 3) 'Two HTTPS ports plus health listener expected.'
Assert ($both.apps.http.servers['proxy-28444'].routes[0].handle[0].transport.tls.server_name -eq 'localhost') 'Upstream TLS must verify the target host.'
$conflict = New-TestRoute 'https://8.8.8.8:28445'
$conflict.tls = 'internal'
Reject { New-WindowsProxyConfig @($public, $conflict) }
if ($ConfigOutputPath) {
    [IO.File]::WriteAllText($ConfigOutputPath, ((New-WindowsProxyConfig @($route, $second, $public)) | ConvertTo-Json -Depth 32), (New-Object Text.UTF8Encoding $false))
}

# Exercise real state files, locking, ownership and rollback without installing a
# scheduled task or changing the machine's certificate store.
$fixture = Join-Path $env:TEMP ('srvx-proxy-win-' + [guid]::NewGuid().ToString('N'))
$script:ProxyState = $fixture
$script:ProxyRoutes = Join-Path $fixture 'routes'
$script:ProxyConfig = Join-Path $fixture 'caddy.json'
$script:FailReloadOnce = $false
function Invoke-WindowsProxyCaddy([string]$Verb) {
    if ($Verb -eq 'reload' -and $script:FailReloadOnce) { $script:FailReloadOnce = $false; throw 'Port occupied' }
}
$listener = $null
$inputBefore = [Console]::In
try {
    $null = New-Item -ItemType Directory -Path $script:ProxyRoutes -Force
    Write-WindowsProxyFile $script:ProxyConfig ((New-WindowsProxyConfig @()) | ConvertTo-Json -Depth 32)
    Update-WindowsProxyRoute 'add' $route
    $path = Join-Path $script:ProxyRoutes ($route.id + '.json')
    Assert (Test-Path -LiteralPath $path) 'Route was not saved.'
    $another = New-TestRoute
    Reject { Update-WindowsProxyRoute 'add' $another }
    Update-WindowsProxyRoute 'remove' $another
    Assert (Test-Path -LiteralPath $path) 'Another owner removed the route.'
    $previous = [IO.File]::ReadAllText($script:ProxyConfig)
    $script:FailReloadOnce = $true
    Reject { Update-WindowsProxyRoute 'remove' $route }
    Assert ((Test-Path -LiteralPath $path) -and [IO.File]::ReadAllText($script:ProxyConfig) -eq $previous) 'Failed reload did not restore config and route.'
    Update-WindowsProxyRoute 'remove' $route
    Assert (-not (Test-Path -LiteralPath $path)) 'Route was not removed.'
    $listener = New-Object Net.Sockets.TcpListener([Net.IPAddress]::Loopback, 0)
    $listener.Start()
    $route.tunnelPort = $listener.LocalEndpoint.Port
    [Console]::SetIn((New-Object IO.StringReader ''))
    Invoke-WindowsProxyHold $route
    Assert (-not (Test-Path -LiteralPath $path)) 'EOF did not remove the Windows route.'
    Update-WindowsProxyRoute 'add' $route
    Reset-WindowsProxyBootState 'boot-1'
    Assert (-not (Test-Path -LiteralPath $path)) 'A cold boot must remove stale routes.'
    Update-WindowsProxyRoute 'add' $route
    Reset-WindowsProxyBootState 'boot-1'
    Assert (Test-Path -LiteralPath $path) 'Service restart on the same boot must preserve routes.'
    Reset-WindowsProxyBootState 'boot-2'
    Assert (-not (Test-Path -LiteralPath $path)) 'Next boot did not remove stale routes.'
} finally {
    [Console]::SetIn($inputBefore)
    if ($null -ne $listener) { $listener.Stop() }
    if (Test-Path -LiteralPath $script:ProxyRoutes) {
        Get-ChildItem -LiteralPath $script:ProxyRoutes -File | ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force }
        Remove-Item -LiteralPath $script:ProxyRoutes
    }
    if (Test-Path -LiteralPath $fixture) {
        Get-ChildItem -LiteralPath $fixture -File | ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force }
        Remove-Item -LiteralPath $fixture
    }
}
Write-Output 'Windows proxy tests OK'
