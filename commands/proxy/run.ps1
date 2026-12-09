#Requires -Version 5.0
param([Parameter(ValueFromRemainingArguments = $true)][string[]]$CliArgs = @())
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'options.ps1')
$srvxRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
. (Join-Path $srvxRoot 'shared\ssh\windows_transport.ps1')
$script:cachedSshPassword = ''

function Show-ProxyUsage {
    @'
srvx proxy setup
srvx proxy --target http://localhost:5173 [options]

Windows/Linux server with SSH access from config.bat.
Linux: systemd and root/sudo. Windows: administrative SSH account.
setup installs dedicated Caddy with autostart; run keeps an SSH tunnel open.

  --url https://HOST:PORT  Complete public URL (domain or IP)
  --domain HOST           Shorthand for https://HOST:443
  --port PORT             Override the default port (8443 without --domain)
  --tls auto|public|internal
                          auto: private/local IP -> internal CA, otherwise ACME
  --json                  Print connection details as JSON on stdout
  --dry-run               Show connection details without connecting/writing files
  --help                  Show help without loading config.bat

Examples:
  srvx proxy setup
  srvx proxy --target http://localhost:5173
  srvx proxy --target http://localhost:5173 --domain web.dev.example.com
  srvx proxy --target http://localhost:5173 --url https://203.0.113.10:8443
  srvx proxy --target http://localhost:3000 --port 8444

Public certificates require inbound TCP 80 (or 443) for ACME validation, even
when the URL uses port 8443. Allow the chosen HTTPS port through the firewall.
Internal CA: the root certificate is saved as .srvx/proxy-ca.crt; install it in
the trusted root store on each client. srvx does not install trust automatically.
Connection details, including the actual Vite HMR clientPort, are saved to
.srvx/proxy.json. Ctrl+C closes the tunnel and removes its proxy route.
'@ | Write-Output
}

function Write-ProxyStatus([string]$Message) { [Console]::Error.WriteLine($Message) }
function ConvertTo-ProxyBase64([string]$Value) { return [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($Value)) }

function Get-ProxyRootCommand([string]$Command) {
    if ($env:USER -eq 'root') { return $Command }
    if ($env:AUTO_SUDO -ne '1') { throw 'Proxy management needs root or AUTO_SUDO=1 and sudo access.' }
    if ($env:B64_SUDO_PASS) {
        # Preserve SSH stdin for the route lifetime. sudo -S would consume it.
        # The short-lived askpass file is mode 700 and deleted after sudo exits.
        return ('a=$(mktemp); chmod 700 "$a"; trap ''rm -f -- "$a"'' EXIT; ' +
            'printf ''#!/bin/sh\nprintf "%%s" "' + $env:B64_SUDO_PASS + '" | base64 -d\n'' > "$a"; ' +
            'SUDO_ASKPASS="$a" sudo -A -- ' + $Command + '; e=$?; exit "$e"')
    }
    return ('sudo -n -- ' + $Command)
}

function Get-ProxyManageCommand([string]$Action, [string]$Payload = '') {
    if ($Action -notin @('check', 'hold', 'remove', 'ca')) { throw 'Invalid proxy action.' }
    if ($Payload -and $Payload -notmatch '^[A-Za-z0-9+/=]+$') { throw 'Invalid proxy payload.' }
    if ($env:SERVER_OS -eq 'windows') {
        $command = "& (Join-Path `$env:ProgramData 'srvx-proxy\manage.ps1') -Action $Action"
        if ($Payload) { $command += " -ParamsBase64 $Payload" }
        return ('powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand ' + [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($command)))
    }
    $command = 'python3 /usr/local/lib/srvx-proxy/manage.py ' + $Action
    if ($Payload) { $command += ' ' + $Payload }
    return Get-ProxyRootCommand $command
}

function Invoke-ProxyControl([hashtable]$Connection, [string]$Command) {
    $result = Invoke-RemoteViaSsh @Connection -RemoteCommand $Command -CaptureOutput 6>$null
    if ($result.ExitCode -ne 0) { throw ("Remote proxy command failed (exit $($result.ExitCode)):`n" + ($result.Output -join "`n")) }
    return $result.Output
}

function Install-ProxyService([hashtable]$Connection) {
    if ($env:SERVER_OS -eq 'windows') {
        $result = Invoke-RemoteScriptFileViaSsh @Connection -ScriptPath (Join-Path $PSScriptRoot 'remote\windows.ps1') -RemoteArguments @('-Action', 'Setup') -RemotePrefix 'srvx-proxy' -CaptureOutput 6>$null
        if ($result.ExitCode -ne 0 -or $result.Output -notcontains 'SRVX_PROXY_OK') { throw ('Windows proxy setup failed: ' + ($result.Output -join "`n")) }
        foreach ($line in $result.Output) { Write-ProxyStatus $line }
        return
    }
    $tag = 'srvx-proxy-' + [guid]::NewGuid().ToString('N')
    $remoteSetup = $tag + '.sh'
    $remoteManager = $tag + '.py'
    try {
        foreach ($file in @(@{ Local = 'remote\setup.sh'; Remote = $remoteSetup }, @{ Local = 'remote\manage.py'; Remote = $remoteManager })) {
            $copy = Invoke-RemoteViaSsh @Connection -LocalFile (Join-Path $PSScriptRoot $file.Local) -RemoteFile $file.Remote -CaptureOutput 6>$null
            if ($copy.ExitCode -ne 0) { throw ('SCP failed: ' + ($copy.Output -join "`n")) }
        }
        # Normalize checkout line endings before running on Linux.
        $normalize = "sed -i 's/\r`$//' $remoteSetup $remoteManager; "
        $command = $normalize + (Get-ProxyRootCommand ("bash $remoteSetup $remoteManager"))
        $lines = @(Invoke-ProxyControl $Connection $command)
        if ($lines -notcontains 'SRVX_PROXY_OK') { throw 'Setup did not confirm the service is running.' }
        foreach ($line in $lines) { Write-ProxyStatus $line }
    } finally {
        $null = Invoke-RemoteViaSsh @Connection -RemoteCommand ("rm -f -- $remoteSetup $remoteManager") -CaptureOutput 6>$null
    }
}

function Start-ProxyTunnel([hashtable]$Connection, $Route, [string]$RemoteCommand) {
    $ssh = Get-Command ssh.exe -ErrorAction Stop
    $argsList = @('-T', '-p', [string]$Connection.Port, '-o', 'ExitOnForwardFailure=yes',
        '-o', 'StrictHostKeyChecking=accept-new', '-o', 'ConnectTimeout=10',
        '-o', 'ServerAliveInterval=15', '-o', 'ServerAliveCountMax=3', '-o', 'TCPKeepAlive=yes')
    if ($Connection.SshKey -and (Test-Path -LiteralPath $Connection.SshKey)) { $argsList += @('-i', $Connection.SshKey, '-o', 'IdentitiesOnly=yes') }
    $targetHost = $Route.targetHost
    if ($targetHost.Contains(':')) { $targetHost = '[' + $targetHost + ']' }
    $argsList += @('-R', ("127.0.0.1:$($Route.tunnelPort):${targetHost}:$($Route.targetPort)"),
        ($Connection.User + '@' + $Connection.Server), $RemoteCommand)
    # Quote using the Windows CRT rules; no cmd.exe interpretation occurs here.
    $quoted = @($argsList | ForEach-Object {
        if ($_ -notmatch '[\s"]') { $_ } else { '"' + ([regex]::Replace($_, '(\\*)"', '$1$1\"') -replace '(\\+)$', '$1$1') + '"' }
    }) -join ' '
    $start = New-Object Diagnostics.ProcessStartInfo
    $start.FileName = $ssh.Source
    $start.Arguments = $quoted
    $start.UseShellExecute = $false
    $start.RedirectStandardInput = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    return [Diagnostics.Process]::Start($start)
}

$process = $null
$askpass = ''
$route = $null
$connection = $null
$statePath = ''
$lease = ''
$oldAsk = $env:SSH_ASKPASS
$oldAskRequire = $env:SSH_ASKPASS_REQUIRE
$oldDisplay = $env:DISPLAY
$oldPass = $env:SRVX_PROXY_SSH_PASSWORD
try {
    $options = Read-ProxyOptions $CliArgs
    if ($options.Help -or $CliArgs.Count -eq 0) { Show-ProxyUsage; exit 0 }
    if ($env:SERVER_OS -notin @('linux', 'windows')) { throw 'Set SERVER_OS=linux or SERVER_OS=windows in config.bat.' }
    if (-not $env:SERVER -or -not $env:USER) { throw 'Set SERVER and USER in config.bat (srvx init).' }
    $connection = @{ Server = $env:SERVER; Port = (ConvertTo-ProxyPort $env:PORT); User = $env:USER; SshKey = $env:SSH_KEY; PasswordFile = $env:PASSWORD_FILE }
    if ($options.Action -eq 'setup') {
        if ($options.DryRun) { Write-Output ('Would install dedicated Caddy with autostart on the configured ' + $env:SERVER_OS + ' server.'); exit 0 }
        Install-ProxyService $connection
        Write-ProxyStatus 'Proxy service installed. Run: srvx proxy --target http://localhost:5173'
        exit 0
    }
    $route = New-ProxyRoute $options $env:SERVER (Get-Random -Minimum 20000 -Maximum 60000)
    $info = Get-ProxyConnectionInfo $route
    if ($options.DryRun) { $info | ConvertTo-Json -Depth 6; exit 0 }
    if (-not (Test-TcpPortLocal $route.targetHost $route.targetPort)) { throw "Target is not listening: $($route.target)" }
    $check = @(Invoke-ProxyControl $connection (Get-ProxyManageCommand 'check'))
    if ($check -notcontains 'SRVX_PROXY_OK') { throw 'Run srvx proxy setup first.' }
    $payload = ConvertTo-ProxyBase64 ($route | ConvertTo-Json -Compress)
    $command = Get-ProxyManageCommand 'hold' $payload
    $password = $script:cachedSshPassword
    if (-not $password) { $password = Get-SshPasswordFromFile $connection.PasswordFile }
    if ($password) {
        $askpass = Join-Path $env:TEMP ('srvx-proxy-askpass-' + [guid]::NewGuid().ToString('N') + '.cmd')
        [IO.File]::WriteAllText($askpass, "@echo off`r`npowershell.exe -NoProfile -NonInteractive -Command `"[Console]::Out.WriteLine([Environment]::GetEnvironmentVariable('SRVX_PROXY_SSH_PASSWORD'))`"`r`n", [Text.Encoding]::ASCII)
        $env:SRVX_PROXY_SSH_PASSWORD = $password
        $env:SSH_ASKPASS = $askpass
        $env:SSH_ASKPASS_REQUIRE = 'force'
        $env:DISPLAY = '1'
    }
    $process = Start-ProxyTunnel $connection $route $command
    $errorOutput = $process.StandardError.ReadToEndAsync()
    $ready = $process.StandardOutput.ReadLineAsync()
    $deadline = [DateTime]::UtcNow.AddSeconds(60)
    while (-not $ready.IsCompleted -and -not $process.HasExited -and [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 100 }
    if (-not $ready.IsCompleted -or $ready.GetAwaiter().GetResult() -ne 'SRVX_PROXY_READY') {
        if (-not $process.HasExited) { $process.Kill() }
        $process.WaitForExit()
        throw ('Could not start proxy. Check srvx proxy setup, sudo, forwarding and port conflicts.' + "`n" + $errorOutput.GetAwaiter().GetResult())
    }
    $projectDir = if ($env:PROJECT_DIR) { $env:PROJECT_DIR } else { (Get-Location).Path }
    $stateDir = Join-Path $projectDir '.srvx'
    $null = New-Item -ItemType Directory -Path $stateDir -Force
    if ($route.tls -eq 'internal') {
        $ca = @(Invoke-ProxyControl $connection (Get-ProxyManageCommand 'ca'))
        $pem = ($ca -join "`n")
        if ($pem -notmatch '(?s)-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----') { throw 'Could not retrieve the internal root CA.' }
        [IO.File]::WriteAllText((Join-Path $stateDir 'proxy-ca.crt'), ($Matches[0] + "`n"), [Text.Encoding]::ASCII)
        Write-ProxyStatus ('Internal CA: trust ' + (Join-Path $stateDir 'proxy-ca.crt') + ' on each client to avoid browser certificate errors.')
    }
    # Each URL gets its own state file; proxy.json tracks the most recently
    # started tunnel. A lease prevents one process from deleting another's file.
    $lease = $route.lease
    $info['lease'] = $lease
    $statePath = Join-Path $stateDir ('proxy-' + $route.id + '.json')
    $json = $info | ConvertTo-Json -Depth 6
    [IO.File]::WriteAllText($statePath, $json, (New-Object Text.UTF8Encoding $false))
    [IO.File]::WriteAllText((Join-Path $stateDir 'proxy.json'), $json, (New-Object Text.UTF8Encoding $false))
    if ($options.Json) { Write-Output ($info | ConvertTo-Json -Depth 6 -Compress) }
    else { Write-Output ('PUBLIC_URL=' + $route.url) }
    Write-ProxyStatus 'Tunnel connected. Caddy manages certificate issuance/renewal; public ACME needs inbound TCP 80 or 443. Ctrl+C stops the proxy.'
    while (-not $process.WaitForExit(250)) { }
    if ($process.ExitCode -ne 0) { throw ('SSH tunnel ended: ' + $errorOutput.GetAwaiter().GetResult()) }
} catch {
    [Console]::Error.WriteLine('[ERROR] ' + $_.Exception.Message)
    exit 1
} finally {
    if ($null -ne $process) {
        if (-not $process.HasExited) {
            # EOF lets the remote holder remove its route before SSH exits.
            $process.StandardInput.Close()
            if (-not $process.WaitForExit(8000)) { $process.Kill(); $process.WaitForExit() }
        }
        $process.Dispose()
    }
    $env:SSH_ASKPASS = $oldAsk
    $env:SSH_ASKPASS_REQUIRE = $oldAskRequire
    $env:DISPLAY = $oldDisplay
    $env:SRVX_PROXY_SSH_PASSWORD = $oldPass
    if ($askpass -and (Test-Path -LiteralPath $askpass)) { Remove-Item -LiteralPath $askpass -Force }
    if ($statePath) {
        foreach ($file in @($statePath, (Join-Path (Split-Path -Parent $statePath) 'proxy.json'))) {
            if (Test-Path -LiteralPath $file) {
                try { if ((Get-Content -LiteralPath $file -Raw | ConvertFrom-Json).lease -eq $lease) { Remove-Item -LiteralPath $file -Force } }
                catch { Write-ProxyStatus ('Could not remove local proxy state: ' + $_.Exception.Message) }
            }
        }
    }
}
