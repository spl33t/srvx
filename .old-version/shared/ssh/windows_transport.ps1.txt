#Requires -Version 5.0
<# Shared SSH/SCP transport for Windows targets. #>

param(
    [ValidateSet('', 'RunFile')][string]$Action = '',
    [string]$LocalFile = '',
    [switch]$RequireElevated,
    [switch]$CheckOnly
)

function Get-SshPasswordFromFile {
    param([string]$PasswordFile)
    if ([string]::IsNullOrWhiteSpace($PasswordFile) -or -not (Test-Path -LiteralPath $PasswordFile)) {
        return ''
    }
    $sshPass = ''
    $fallback = ''
    foreach ($raw in [IO.File]::ReadAllLines($PasswordFile, [Text.Encoding]::UTF8)) {
        $line = $raw.Trim()
        if (-not $line -or $line.StartsWith('#')) { continue }
        $idx = $line.IndexOf('=')
        if ($idx -lt 0) {
            if (-not $fallback -and $line -ne 'placeholder') { $fallback = $line }
            continue
        }
        $k = $line.Substring(0, $idx).Trim().ToUpperInvariant()
        $v = $line.Substring($idx + 1)
        if ($v -eq 'placeholder' -or -not $v) { continue }
        if ($k -in @('SSH', 'SSH_PASSWORD', 'USER')) { $sshPass = $v }
    }
    if ($sshPass) { return $sshPass }
    return $fallback
}

function Test-TcpPortLocal([string]$HostName, [int]$Port) {
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $iar = $client.BeginConnect($HostName, $Port, $null, $null)
        if (-not $iar.AsyncWaitHandle.WaitOne(2000, $false)) { return $false }
        $client.EndConnect($iar)
        return $true
    } catch {
        return $false
    } finally {
        $client.Dispose()
    }
}

function Invoke-SshProcess {
    param(
        [Parameter(Mandatory = $true)][string]$SshExePath,
        [Parameter(Mandatory = $true)][string[]]$ArgList,
        [switch]$CaptureOutput
    )

    $escapedArgs = @($ArgList | ForEach-Object {
        $a = [string]$_
        if ($a -match '[\s"]') { '"' + ($a -replace '"', '\"') + '"' } else { $a }
    }) -join ' '

    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $SshExePath
    $psi.Arguments = $escapedArgs
    $psi.UseShellExecute = $false
    $psi.RedirectStandardInput = $false
    $psi.RedirectStandardOutput = [bool]$CaptureOutput
    $psi.RedirectStandardError = $true

    $proc = [System.Diagnostics.Process]::Start($psi)
    $lines = New-Object System.Collections.Generic.List[string]
    $errTask = $proc.StandardError.ReadToEndAsync()
    if ($CaptureOutput) {
        $stdOut = $proc.StandardOutput.ReadToEnd()
        if (-not [string]::IsNullOrEmpty($stdOut)) {
            foreach ($ln in ($stdOut -split "`r?`n")) {
                if ($ln -ne '') { $lines.Add($ln) }
            }
        }
    }
    $stdErr = $errTask.GetAwaiter().GetResult()
    if (-not [string]::IsNullOrEmpty($stdErr)) {
        foreach ($ln in ($stdErr -split "`r?`n")) {
            if ($ln -ne '') {
                $lines.Add($ln)
                if (-not $CaptureOutput) { Write-Host $ln }
            }
        }
    }
    $proc.WaitForExit()
    return @{ ExitCode = $proc.ExitCode; Output = $lines.ToArray() }
}

function Invoke-RemoteViaSsh {
    param(
        [Parameter(Mandatory = $true)][string]$Server,
        [Parameter(Mandatory = $true)][int]$Port,
        [Parameter(Mandatory = $true)][string]$User,
        [string]$SshKey,
        [string]$PasswordFile,
        [string]$RemoteCommand = '',
        [string]$LocalFile = '',
        [string]$RemoteFile = '',
        [switch]$CaptureOutput
    )

    $isCopy = -not [string]::IsNullOrWhiteSpace($LocalFile)
    if ($isCopy -and [string]::IsNullOrWhiteSpace($RemoteFile)) { throw 'RemoteFile is required for SCP.' }
    if (-not $isCopy -and [string]::IsNullOrWhiteSpace($RemoteCommand)) { throw 'RemoteCommand is required for SSH.' }
    $sshExe = Get-Command $(if ($isCopy) { 'scp.exe' } else { 'ssh.exe' }) -ErrorAction SilentlyContinue
    if (-not $sshExe) { return @{ Status = 'Unavailable'; ExitCode = 1; Output = @() } }

    $portArgs = if ($isCopy) { @('-P', "$Port") } else { @('-n', '-p', "$Port") }
    $targetArgs = if ($isCopy) { @($LocalFile, "${User}@${Server}:$RemoteFile") } else { @("$User@$Server", $RemoteCommand) }
    $aliveInterval = 15
    if ($env:SERVER_ALIVE_INTERVAL -and [int]::TryParse($env:SERVER_ALIVE_INTERVAL, [ref]$aliveInterval) -and $aliveInterval -gt 0) { } else { $aliveInterval = 15 }
    $aliveCount = 40
    if ($env:SERVER_ALIVE_COUNT_MAX -and [int]::TryParse($env:SERVER_ALIVE_COUNT_MAX, [ref]$aliveCount) -and $aliveCount -gt 0) {
        if ($aliveCount -lt 40) { $aliveCount = 40 }
    } else {
        $aliveCount = 40
    }

    # 1. Try SSH key first
    if ($SshKey -and (Test-Path -LiteralPath $SshKey)) {
        $fixKey = Join-Path $srvxRoot 'shared\ssh\fix_key.bat'
        if (Test-Path -LiteralPath $fixKey) {
            & cmd.exe /c "`"$fixKey`" `"$SshKey`"" | Out-Null
        }
        Write-Host '[1/2] Подключение по SSH-ключу...'
        [string[]]$keyArgs = $portArgs + @(
            '-i', $SshKey,
            '-o', 'IdentitiesOnly=yes',
            '-o', 'BatchMode=yes',
            '-o', 'PreferredAuthentications=publickey',
            '-o', 'PasswordAuthentication=no',
            '-o', 'StrictHostKeyChecking=accept-new',
            '-o', "ServerAliveInterval=$aliveInterval",
            '-o', "ServerAliveCountMax=$aliveCount",
            '-o', 'TCPKeepAlive=yes',
            '-o', 'ConnectTimeout=10'
        ) + $targetArgs
        $res = Invoke-SshProcess -SshExePath $sshExe.Source -ArgList $keyArgs -CaptureOutput:$CaptureOutput
        if ($res.ExitCode -eq 0) { return @{ Status = 'Success'; ExitCode = 0; Output = $res.Output } }
        if ($res.ExitCode -ne 255) {
            if ($CaptureOutput -and $res.Output.Count -gt 0) { $res.Output | ForEach-Object { Write-Host $_ } }
            return @{ Status = 'RemoteFailed'; ExitCode = $res.ExitCode; Output = $res.Output }
        }
        Write-Host '[!] Вход по SSH-ключу не удался, пробуем пароль...'
    }

    # 2. Password auth via SSH_ASKPASS (from cache, password.txt, or one secure prompt)
    $fromFile = $false
    $password = $script:cachedSshPassword
    if (-not $password) {
        $password = Get-SshPasswordFromFile -PasswordFile $PasswordFile
        if ($password) { $fromFile = $true }
    }

    for ($attempt = 0; $attempt -lt 2; $attempt++) {
        if (-not $password) {
            $sec = Read-Host ("Пароль SSH для $User@$Server") -AsSecureString
            if ($null -eq $sec) { return @{ Status = 'AuthFailed'; ExitCode = 1; Output = @() } }
            $bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($sec)
            try {
                $password = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr)
            } finally {
                [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr)
            }
            $fromFile = $false
        }
        if (-not $password) { return @{ Status = 'AuthFailed'; ExitCode = 1; Output = @() } }
        $script:cachedSshPassword = $password

        $askpass = Join-Path $env:TEMP ('srvx-askpass-' + [guid]::NewGuid().ToString('N') + '.cmd')
        $prevPass = $env:SSH_PASSWORD
        $prevAsk = $env:SSH_ASKPASS
        $prevReq = $env:SSH_ASKPASS_REQUIRE
        $prevDisp = $env:DISPLAY
        try {
            $cmdLines = "@echo off`r`npowershell.exe -NoProfile -NonInteractive -Command `"[Console]::Out.WriteLine([Environment]::GetEnvironmentVariable('SSH_PASSWORD'))`"`r`n"
            [IO.File]::WriteAllText($askpass, $cmdLines, [Text.Encoding]::ASCII)
            $env:SSH_PASSWORD = $password
            $env:SSH_ASKPASS = $askpass
            $env:SSH_ASKPASS_REQUIRE = 'force'
            $env:DISPLAY = '1'

            Write-Host '[2/2] Подключение по SSH с паролем...'
            [string[]]$passArgs = $portArgs + @(
                '-o', 'PreferredAuthentications=password',
                '-o', 'PubkeyAuthentication=no',
                '-o', 'PasswordAuthentication=yes',
                '-o', 'KbdInteractiveAuthentication=no',
                '-o', 'NumberOfPasswordPrompts=1',
                '-o', 'StrictHostKeyChecking=accept-new',
                '-o', "ServerAliveInterval=$aliveInterval",
                '-o', "ServerAliveCountMax=$aliveCount",
                '-o', 'TCPKeepAlive=yes',
                '-o', 'ConnectTimeout=10'
            ) + $targetArgs
            $res = Invoke-SshProcess -SshExePath $sshExe.Source -ArgList $passArgs -CaptureOutput:$CaptureOutput
            if ($res.ExitCode -eq 0) { return @{ Status = 'Success'; ExitCode = 0; Output = $res.Output } }
            if ($res.ExitCode -ne 255) {
                if ($CaptureOutput -and $res.Output.Count -gt 0) { $res.Output | ForEach-Object { Write-Host $_ } }
                return @{ Status = 'RemoteFailed'; ExitCode = $res.ExitCode; Output = $res.Output }
            }
            $script:cachedSshPassword = ''
            if ($res.Output.Count -gt 0) {
                $res.Output | ForEach-Object { Write-Host ('  [ssh] ' + $_) }
            }
            if ($fromFile -and (($res.Output -join "`n") -match '(?i)Permission denied|Authentication failed|Access denied')) {
                Write-Host '[!] Пароль из password.txt не подошёл (или SSH отклонил вход). Введите пароль вручную:'
                $password = ''
                continue
            }
            return @{ Status = 'TransportFailed'; ExitCode = $res.ExitCode; Output = $res.Output }
        } finally {
            $env:SSH_PASSWORD = $prevPass
            $env:SSH_ASKPASS = $prevAsk
            $env:SSH_ASKPASS_REQUIRE = $prevReq
            $env:DISPLAY = $prevDisp
            $password = ''
            if (Test-Path -LiteralPath $askpass) { Remove-Item -LiteralPath $askpass -Force -ErrorAction SilentlyContinue }
        }
    }
    return @{ Status = 'TransportFailed'; ExitCode = 255; Output = @() }
}

function Build-RemoteFileCleanupCommand {
    param([Parameter(Mandatory = $true)][string]$RemoteFile)
    if ($RemoteFile -notmatch '^srvx-[a-z0-9-]+-[0-9a-f]{32}\.ps1$') {
        throw 'Invalid temporary script name.'
    }
    $command = "Remove-Item -LiteralPath (Join-Path (Get-Location).Path '$RemoteFile') -Force -ErrorAction SilentlyContinue"
    $encoded = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($command))
    return ('powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand ' + $encoded)
}

function Invoke-RemoteScriptFileViaSsh {
    param(
        [Parameter(Mandatory = $true)][string]$Server,
        [Parameter(Mandatory = $true)][int]$Port,
        [Parameter(Mandatory = $true)][string]$User,
        [string]$SshKey = '',
        [string]$PasswordFile = '',
        [Parameter(Mandatory = $true)][string]$ScriptPath,
        [string[]]$RemoteArguments = @(),
        [string]$RemotePrefix = 'srvx-script',
        [switch]$CaptureOutput
    )
    if (-not (Test-Path -LiteralPath $ScriptPath -PathType Leaf)) { throw "Script not found: $ScriptPath" }
    if ($RemotePrefix -notmatch '^srvx-[a-z0-9-]+$') { throw 'Invalid temporary script prefix.' }
    foreach ($arg in $RemoteArguments) {
        if ($arg -notmatch '^[A-Za-z0-9+/_=.-]+$') { throw "Unsupported remote argument: $arg" }
    }

    $sshArgs = @{
        Server       = $Server
        Port         = $Port
        User         = $User
        SshKey       = $SshKey
        PasswordFile = $PasswordFile
    }
    $remoteFile = $RemotePrefix + '-' + [guid]::NewGuid().ToString('N') + '.ps1'
    Write-Host '[INFO] Передаём временный скрипт по SCP...'
    $copyResult = Invoke-RemoteViaSsh @sshArgs -LocalFile $ScriptPath -RemoteFile $remoteFile -CaptureOutput
    if ($copyResult.Status -ne 'Success') { return $copyResult }

    $remoteCommand = 'powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File ' + $remoteFile
    if ($RemoteArguments.Count -gt 0) { $remoteCommand += ' ' + ($RemoteArguments -join ' ') }
    try {
        return (Invoke-RemoteViaSsh @sshArgs -RemoteCommand $remoteCommand -CaptureOutput:$CaptureOutput)
    } finally {
        $cleanupCommand = Build-RemoteFileCleanupCommand -RemoteFile $remoteFile
        $null = Invoke-RemoteViaSsh @sshArgs -RemoteCommand $cleanupCommand -CaptureOutput
    }
}

if ($Action -eq 'RunFile') {
    $ErrorActionPreference = 'Stop'
    try {
        if ($env:SERVER_OS -ine 'windows') { throw 'RunFile is supported only for Windows targets.' }
        if (-not $env:SERVER -or -not $env:USER) { throw 'SERVER and USER are required.' }
        $srvxRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
        $script:cachedSshPassword = ''
        $port = 22
        if ($env:PORT -and [int]::TryParse($env:PORT, [ref]$port)) { } else { $port = 22 }
        $remoteArgs = @()
        if ($RequireElevated) { $remoteArgs += '-RequireElevated' }
        if ($CheckOnly) { $remoteArgs += '-CheckOnly' }
        $result = Invoke-RemoteScriptFileViaSsh -Server $env:SERVER -Port $port -User $env:USER `
            -SshKey $env:SSH_KEY -PasswordFile $env:PASSWORD_FILE -ScriptPath $LocalFile `
            -RemoteArguments $remoteArgs -RemotePrefix 'srvx-setup'
        exit $result.ExitCode
    } catch {
        Write-Host ('[ERROR] ' + $_.Exception.Message)
        exit 1
    }
}
