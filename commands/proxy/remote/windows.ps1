#Requires -Version 5.0
param(
    [ValidateSet('Setup', 'Service', 'Check', 'Hold', 'Remove', 'Ca')][string]$Action = 'Check',
    [string]$ParamsBase64 = '',
    [switch]$FunctionsOnly
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$script:ProxyBase = Join-Path $env:ProgramData 'srvx-proxy'
$script:ProxyState = Join-Path $script:ProxyBase 'state'
$script:ProxyRoutes = Join-Path $script:ProxyState 'routes'
$script:ProxyConfig = Join-Path $script:ProxyState 'caddy.json'
$script:ProxyCaddy = Join-Path $script:ProxyBase 'caddy.exe'
$script:ProxyTask = 'srvx-proxy'

function New-WindowsProxyConfig([object[]]$Routes) {
    $servers = [ordered]@{ health = @{ listen = @('127.0.0.1:20192'); routes = @(@{ handle = @(@{ handler = 'static_response'; body = "srvx proxy`n" }) }) } }
    $policies = [ordered]@{}
    foreach ($route in @($Routes | Sort-Object id)) {
        $key = 'proxy-' + $route.port
        if (-not $servers.Contains($key)) {
            $servers[$key] = @{ listen = @(':' + $route.port); routes = @(); tls_connection_policies = @(@{}); automatic_https = @{ disable_redirects = $true } }
        }
        $server = $servers[$key]
        if ($route.ip) {
            $policy = $server.tls_connection_policies[0]
            if ($policy.ContainsKey('default_sni') -and $policy.default_sni -ne $route.host) { throw 'Different IPs on one port require separate ports.' }
            $policy.default_sni = $route.host
        }
        $transport = @{ protocol = 'http' }
        if ($route.targetScheme -eq 'https') { $transport.tls = @{ server_name = $route.targetHost } }
        $server.routes += @{
            match = @(@{ host = @($route.host) }); terminal = $true
            handle = @(@{ handler = 'reverse_proxy'; upstreams = @(@{ dial = '127.0.0.1:' + $route.tunnelPort }); transport = $transport
                headers = @{ request = @{ set = @{ Host = @($route.targetAuthority) } } } })
        }
        $issuer = if ($route.tls -eq 'internal') { @{ module = 'internal' } } else { @{ module = 'acme'; ca = 'https://acme-v02.api.letsencrypt.org/directory' } }
        if ($route.ip -and $route.tls -eq 'public') { $issuer.profile = 'shortlived' }
        if ($policies.Contains($route.host) -and $policies[$route.host].mode -ne $route.tls) { throw 'Use the same TLS mode for the same host on all ports.' }
        $policies[$route.host] = @{ subjects = @($route.host); issuers = @($issuer); mode = $route.tls }
    }
    $apps = @{ http = @{ servers = $servers } }
    if ($policies.Count) {
        $items = @($policies.Values | ForEach-Object { @{ subjects = $_.subjects; issuers = $_.issuers } })
        $apps.tls = @{ automation = @{ policies = $items } }
    }
    if (@($Routes | Where-Object { $_.tls -eq 'internal' }).Count) { $apps.pki = @{ certificate_authorities = @{ local = @{ install_trust = $false } } } }
    return @{ admin = @{ listen = '127.0.0.1:20191' }; apps = $apps }
}

function Assert-WindowsProxyRoute($Route) {
    if ($Route.id -notmatch '^[0-9a-f]{24}$' -or $Route.lease -notmatch '^[0-9a-f]{32}$' -or $Route.host -notmatch '^[a-z0-9.:-]+$' -or
        $Route.port -lt 1 -or $Route.port -gt 65535 -or $Route.port -in @(80, 20191, 20192) -or
        $Route.tunnelPort -lt 1024 -or $Route.tunnelPort -gt 65535 -or $Route.tls -notin @('public', 'internal') -or $Route.targetScheme -notin @('http', 'https')) {
        throw 'Invalid proxy route.'
    }
    $ip = $null
    if ([Net.IPAddress]::TryParse($Route.host, [ref]$ip) -ne [bool]$Route.ip) { throw 'IP flag does not match host.' }
    foreach ($value in @($Route.targetHost, $Route.targetAuthority)) { if (-not $value -or $value -match '[\s{}]') { throw 'Invalid target address.' } }
}

function Write-WindowsProxyFile([string]$Path, [string]$Content) {
    $temp = Join-Path (Split-Path -Parent $Path) ('.srvx-' + [guid]::NewGuid().ToString('N'))
    try {
        [IO.File]::WriteAllText($temp, $Content, (New-Object Text.UTF8Encoding $false))
        if (Test-Path -LiteralPath $Path) { [IO.File]::Replace($temp, $Path, [NullString]::Value) }
        else { [IO.File]::Move($temp, $Path) }
    } finally { if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force } }
}

function Invoke-WindowsProxyCaddy([string]$Verb) {
    $start = New-Object Diagnostics.ProcessStartInfo
    $start.FileName = $script:ProxyCaddy
    $start.Arguments = $Verb + ' --config "' + $script:ProxyConfig + '"'
    if ($Verb -eq 'reload') { $start.Arguments += ' --address 127.0.0.1:20191' }
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $process = [Diagnostics.Process]::Start($start)
    try {
        $errorTask = $process.StandardError.ReadToEndAsync()
        $output = $process.StandardOutput.ReadToEnd()
        $process.WaitForExit()
        $errors = $errorTask.GetAwaiter().GetResult()
        if ($process.ExitCode -ne 0) { throw ("Caddy $Verb failed: " + $output + $errors) }
    } finally { $process.Dispose() }
}

function Set-WindowsProxyRoutes([object[]]$Routes) {
    $previous = [IO.File]::ReadAllText($script:ProxyConfig)
    Write-WindowsProxyFile $script:ProxyConfig ((New-WindowsProxyConfig $Routes) | ConvertTo-Json -Depth 32 -Compress)
    try { Invoke-WindowsProxyCaddy 'validate'; Invoke-WindowsProxyCaddy 'reload' }
    catch {
        Write-WindowsProxyFile $script:ProxyConfig $previous
        try { Invoke-WindowsProxyCaddy 'reload' } catch { [Console]::Error.WriteLine($_.Exception.Message) }
        throw
    }
}

function Update-WindowsProxyRoute([string]$Operation, $Route) {
    Assert-WindowsProxyRoute $Route
    $lock = $null
    $deadline = [DateTime]::UtcNow.AddSeconds(30)
    while ($null -eq $lock) {
        try { $lock = [IO.File]::Open((Join-Path $script:ProxyState 'lock'), [IO.FileMode]::OpenOrCreate, [IO.FileAccess]::ReadWrite, [IO.FileShare]::None) }
        catch [IO.IOException] { if ([DateTime]::UtcNow -gt $deadline) { throw }; Start-Sleep -Milliseconds 100 }
    }
    try {
        $routes = @(Get-ChildItem -LiteralPath $script:ProxyRoutes -Filter '*.json' -File | ForEach-Object { [IO.File]::ReadAllText($_.FullName) | ConvertFrom-Json })
        $old = @($routes | Where-Object { $_.id -eq $Route.id })
        if ($Operation -eq 'add' -and $old.Count -and $old[0].lease -ne $Route.lease) { throw 'URL already registered. Stop its proxy first, or choose another port/domain.' }
        if ($Operation -eq 'remove' -and (-not $old.Count -or $old[0].lease -ne $Route.lease)) { return }
        $updated = @($routes | Where-Object { $_.id -ne $Route.id })
        if ($Operation -eq 'add') { $updated += $Route }
        $path = Join-Path $script:ProxyRoutes ($Route.id + '.json')
        if ($Operation -eq 'add') { Write-WindowsProxyFile $path ($Route | ConvertTo-Json -Depth 10 -Compress) }
        else { Remove-Item -LiteralPath $path -Force }
        try { Set-WindowsProxyRoutes $updated }
        catch {
            if ($old.Count) { Write-WindowsProxyFile $path ($old[0] | ConvertTo-Json -Depth 10 -Compress) }
            elseif (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Force }
            throw
        }
    } finally { $lock.Dispose() }
}

function Set-WindowsProxyEnvironment {
    $env:XDG_DATA_HOME = Join-Path $script:ProxyBase 'data'
    $env:XDG_CONFIG_HOME = Join-Path $script:ProxyBase 'config'
}

function Invoke-WindowsProxyHold($Route) {
    try {
        $listeners = @(Get-NetTCPConnection -LocalPort $Route.tunnelPort -State Listen -ErrorAction SilentlyContinue)
        if (-not $listeners.Count -or @($listeners | Where-Object { $_.LocalAddress -ne '127.0.0.1' }).Count) { throw 'SSH forward must listen only on 127.0.0.1. Set GatewayPorts to no or clientspecified.' }
        Update-WindowsProxyRoute 'add' $Route
        [Console]::Out.WriteLine('SRVX_PROXY_READY')
        [Console]::Out.Flush()
        $null = [Console]::In.ReadToEnd()
    } finally { Update-WindowsProxyRoute 'remove' $Route }
}

function Reset-WindowsProxyBootState([string]$Boot) {
    $bootFile = Join-Path $script:ProxyState 'boot'
    if (-not (Test-Path -LiteralPath $bootFile) -or [IO.File]::ReadAllText($bootFile) -ne $Boot) {
        Get-ChildItem -LiteralPath $script:ProxyRoutes -Filter '*.json' -File | ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force }
        Write-WindowsProxyFile $script:ProxyConfig ((New-WindowsProxyConfig @()) | ConvertTo-Json -Depth 32 -Compress)
        Write-WindowsProxyFile $bootFile $Boot
    }
}

function Install-WindowsProxy {
    $null = New-Item -ItemType Directory -Path $script:ProxyBase -Force
    # Only SYSTEM and administrators may modify code/configuration run as SYSTEM.
    $acl = New-Object Security.AccessControl.DirectorySecurity
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($sid in @('S-1-5-18', 'S-1-5-32-544')) {
        $identity = New-Object Security.Principal.SecurityIdentifier $sid
        $rule = New-Object Security.AccessControl.FileSystemAccessRule($identity, 'FullControl', 'ContainerInherit,ObjectInherit', 'None', 'Allow')
        $acl.AddAccessRule($rule)
    }
    Set-Acl -LiteralPath $script:ProxyBase -AclObject $acl
    foreach ($directory in @($script:ProxyState, $script:ProxyRoutes, (Join-Path $script:ProxyBase 'data'), (Join-Path $script:ProxyBase 'config'))) {
        $null = New-Item -ItemType Directory -Path $directory -Force
    }
    if (-not (Test-Path -LiteralPath $script:ProxyCaddy)) {
        $architecture = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
        $arch = switch ($architecture) { 'AMD64' { 'amd64' }; 'ARM64' { 'arm64' }; default { throw 'Supported Windows server architectures: AMD64, ARM64.' } }
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
        $download = Join-Path $script:ProxyBase 'caddy.download.exe'
        try {
            Invoke-WebRequest -UseBasicParsing -Uri ("https://caddyserver.com/api/download?os=windows&arch=$arch") -OutFile $download
            & $download version | Out-Null
            if ($LASTEXITCODE -ne 0) { throw 'Downloaded Caddy could not run.' }
            Move-Item -LiteralPath $download -Destination $script:ProxyCaddy
        } finally { if (Test-Path -LiteralPath $download) { Remove-Item -LiteralPath $download -Force } }
    }
    Copy-Item -LiteralPath $PSCommandPath -Destination (Join-Path $script:ProxyBase 'manage.ps1') -Force
    if (-not (Test-Path -LiteralPath $script:ProxyConfig)) { Write-WindowsProxyFile $script:ProxyConfig ((New-WindowsProxyConfig @()) | ConvertTo-Json -Depth 32 -Compress) }
    $taskAction = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument ('-NoProfile -NonInteractive -ExecutionPolicy Bypass -File "' + (Join-Path $script:ProxyBase 'manage.ps1') + '" -Action Service')
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    $principal = New-ScheduledTaskPrincipal -UserId 'S-1-5-18' -LogonType ServiceAccount -RunLevel Highest
    $existing = Get-ScheduledTask -TaskName $script:ProxyTask -ErrorAction SilentlyContinue
    if ($null -eq $existing) {
        $null = Register-ScheduledTask -TaskName $script:ProxyTask -Description 'srvx HTTPS proxy (Caddy)' -Action $taskAction -Settings $settings -Trigger (New-ScheduledTaskTrigger -AtStartup) -Principal $principal
    } elseif ($existing.Description -ne 'srvx HTTPS proxy (Caddy)') { throw 'A task named srvx-proxy already exists and is not managed by srvx.' }
    if ((Get-ScheduledTask -TaskName $script:ProxyTask).State -ne 'Running') { Start-ScheduledTask -TaskName $script:ProxyTask }
    $deadline = [DateTime]::UtcNow.AddSeconds(20)
    while (-not (Test-WindowsProxyRunning)) { if ([DateTime]::UtcNow -gt $deadline) { throw 'Proxy did not start. Check Caddy logs in ProgramData\srvx-proxy.' }; Start-Sleep -Milliseconds 200 }
    Write-Output 'SRVX_PROXY_OK'
}

function Test-WindowsProxyRunning {
    $task = Get-ScheduledTask -TaskName $script:ProxyTask -ErrorAction SilentlyContinue
    if ($null -eq $task -or $task.State -ne 'Running') { return $false }
    try {
        $response = Invoke-WebRequest -UseBasicParsing -Uri 'http://127.0.0.1:20192/' -TimeoutSec 2
        return $response.Content.Trim() -eq 'srvx proxy'
    } catch { return $false }
}

if ($FunctionsOnly) { return }
try {
    $principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
    if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Use an administrative Windows SSH account for srvx proxy setup/run.' }
    Set-WindowsProxyEnvironment
    switch ($Action) {
        'Setup' { Install-WindowsProxy }
        'Check' { if (-not (Test-WindowsProxyRunning)) { throw 'Run srvx proxy setup first.' }; Write-Output 'SRVX_PROXY_OK' }
        'Ca' { Write-Output ([IO.File]::ReadAllText((Join-Path $env:XDG_DATA_HOME 'caddy\pki\authorities\local\root.crt'))) }
        'Service' {
            $boot = (Get-CimInstance Win32_OperatingSystem).LastBootUpTime.ToUniversalTime().ToString('o')
            Reset-WindowsProxyBootState $boot
            $process = Start-Process -FilePath $script:ProxyCaddy -ArgumentList @('run', '--config', ('"' + $script:ProxyConfig + '"')) -WindowStyle Hidden -PassThru -Wait -RedirectStandardOutput (Join-Path $script:ProxyBase 'caddy.stdout.log') -RedirectStandardError (Join-Path $script:ProxyBase 'caddy.stderr.log')
            exit $process.ExitCode
        }
        { $_ -in @('Hold', 'Remove') } {
            $route = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($ParamsBase64)) | ConvertFrom-Json
            Assert-WindowsProxyRoute $route
            if ($Action -eq 'Remove') { Update-WindowsProxyRoute 'remove' $route; break }
            Invoke-WindowsProxyHold $route
        }
    }
} catch { [Console]::Error.WriteLine('[ERROR] ' + $_.Exception.Message); exit 1 }
