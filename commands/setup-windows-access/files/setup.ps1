# Run in an elevated PowerShell window on the Windows PC you want to reach.
param(
    [ValidateSet('Full', 'OpenSSHOnly')][string]$Mode = 'Full',
    [switch]$CheckOnly,
    [switch]$RequireElevated,
    [string]$LoginUser,
    [string]$ReportTarget,
    [string]$ReportId
)
$ErrorActionPreference = 'Stop'
$sshOnly = $Mode -eq 'OpenSSHOnly'
$issues = New-Object System.Collections.Generic.List[string]
$tailnetAddresses = @('100.64.0.0/10', 'fd7a:115c:a1e0::/48')

function Find-Tailscale {
    foreach ($root in @($env:ProgramFiles, ${env:ProgramFiles(x86)})) {
        if (-not $root) { continue }
        $path = Join-Path $root 'Tailscale\tailscale.exe'
        if (Test-Path -LiteralPath $path) { return $path }
    }
    $command = Get-Command tailscale.exe -ErrorAction SilentlyContinue
    if ($command) { return $command.Source }
    throw 'Tailscale is not installed. Install it and sign in to the tailnet first.'
}

function Send-UserReport {
    $userName = if ($LoginUser) { $LoginUser } else { $env:USERNAME }
    if (-not $ReportTarget -or -not $ReportId) {
        if ($sshOnly) { Write-Host ('On your PC, set user = "' + $userName + '" in srvx.toml, then run srvx ssh.') }
        return
    }
    if ($ReportTarget -notmatch '^100(?:\.\d{1,3}){3}$' -or $ReportId -notmatch '^[a-fA-F0-9]{32}$' -or $userName -notmatch '^[A-Za-z0-9._-]{1,64}$') {
        Write-Warning 'USER report values are invalid. Set user manually in srvx.toml.'
        return
    }
    try {
        $tailscale = Find-Tailscale
        $report = Join-Path $env:TEMP ('srvx-ssh-user-' + $ReportId + '.txt')
        [IO.File]::WriteAllText($report, $userName + "`n", [Text.Encoding]::ASCII)
        & $tailscale file cp $report ($ReportTarget + ':') | Out-Host
        if ($LASTEXITCODE -eq 0) {
            Write-Host ('Username ' + $userName + ' sent to srvx via Taildrop.')
            return
        }
        Write-Warning ('USER report transfer failed with exit code ' + $LASTEXITCODE)
    } catch { Write-Warning ('USER report transfer failed: ' + $_.Exception.Message) }
    Write-Host ('On your PC, set user = "' + $userName + '" in srvx.toml, then run srvx ssh.')
}

function Invoke-SetupStep([string]$Name, [scriptblock]$Action) {
    try {
        & $Action
        Write-Host ('[OK] ' + $Name)
    } catch {
        $script:issues.Add($Name + ': ' + $_.Exception.Message)
        Write-Warning ($Name + ': ' + $_.Exception.Message)
    }
}

function Enable-Service([string]$Name) {
    $service = Get-Service -Name $Name -ErrorAction Stop
    Set-Service -Name $Name -StartupType Automatic -ErrorAction Stop
    if ($service.Status -ne 'Running') { Start-Service -Name $Name -ErrorAction Stop }
}

function Enable-Recovery([string]$Name) {
    $output = & sc.exe failure $Name 'reset=' '86400' 'actions=' 'restart/60000/restart/60000/restart/60000' 2>&1
    if ($LASTEXITCODE -ne 0) { throw ('sc.exe failure: ' + ($output | Out-String).Trim()) }
    $output = & sc.exe failureflag $Name '1' 2>&1
    if ($LASTEXITCODE -ne 0) { throw ('sc.exe failureflag: ' + ($output | Out-String).Trim()) }
}

function Enable-TailnetFirewallRule([string]$Name, [int]$Port) {
    $adapter = Get-NetAdapter -IncludeHidden | Where-Object { $_.InterfaceDescription -match 'Tailscale' } | Select-Object -First 1
    if (-not $adapter) { throw 'Tailscale network adapter was not found.' }
    $rule = Get-NetFirewallRule -Name $Name -ErrorAction SilentlyContinue
    if ($rule) {
        Set-NetFirewallRule -Name $Name -Enabled True -InterfaceAlias $adapter.Name -ErrorAction Stop
        $rule | Get-NetFirewallAddressFilter | Set-NetFirewallAddressFilter -RemoteAddress $script:tailnetAddresses -ErrorAction Stop
        return
    }
    New-NetFirewallRule -Name $Name -DisplayName ('srvx Tailscale TCP ' + $Port) -Direction Inbound -Action Allow -Protocol TCP -LocalPort $Port -RemoteAddress $script:tailnetAddresses -InterfaceAlias $adapter.Name -Profile Any -Enabled True -ErrorAction Stop | Out-Null
}

function Show-Status {
    foreach ($name in @('Tailscale', 'TermService', 'sshd')) {
        $service = Get-Service -Name $name -ErrorAction SilentlyContinue
        if ($service) { Write-Host ('{0}: {1}, startup {2}' -f $name, $service.Status, $service.StartType) }
        else { Write-Host ($name + ': missing') }
    }
    try {
        $tailscale = Find-Tailscale
        $state = & $tailscale status --json | ConvertFrom-Json
        Write-Host ('Tailscale state: ' + $state.BackendState)
        Write-Host ('Tailscale unattended: ' + ((& $tailscale get unattended | Out-String).Trim()))
    } catch { Write-Warning $_.Exception.Message }
    $rdp = Get-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server' -Name fDenyTSConnections -ErrorAction SilentlyContinue
    Write-Host ('RDP enabled: ' + [bool]($rdp -and $rdp.fDenyTSConnections -eq 0))
    foreach ($name in @('Srvx-Tailscale-RDP-In-TCP', 'Srvx-Tailscale-SSH-In-TCP')) {
        $rule = Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue
        Write-Host ($name + ': ' + $(if ($rule) { $rule.Enabled } else { 'missing' }))
    }
    $task = Get-ScheduledTask -TaskName 'srvx-remote-access-watchdog' -ErrorAction SilentlyContinue
    Write-Host ('Watchdog task: ' + $(if ($task) { $task.State } else { 'missing' }))
    $fastBoot = Get-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power' -Name HiberbootEnabled -ErrorAction SilentlyContinue
    Write-Host ('Fast Startup (HiberbootEnabled): ' + $(if ($fastBoot) { $fastBoot.HiberbootEnabled } else { 'unset' }))
    $wuPolicy = Get-ItemProperty -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' -Name NoAutoRebootWithLoggedOnUsers -ErrorAction SilentlyContinue
    Write-Host ('WU NoAutoRebootWithLoggedOnUsers: ' + $(if ($wuPolicy) { $wuPolicy.NoAutoRebootWithLoggedOnUsers } else { 'unset' }))
}

if ($CheckOnly) {
    if ($sshOnly) {
        $service = Get-Service -Name sshd -ErrorAction SilentlyContinue
        Write-Host ('OpenSSH Server: ' + $(if ($service) { $service.Status } else { 'missing' }))
        $rule = Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue
        Write-Host ('OpenSSH firewall rule: ' + $(if ($rule) { $rule.Enabled } else { 'missing' }))
    } else { Show-Status }
    return
}
$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    if ($RequireElevated -or -not $PSCommandPath) {
        throw 'The SSH session is not elevated. Run this script once in an Administrator PowerShell window over RDP.'
    }
    $arguments = '-NoProfile -ExecutionPolicy Bypass -NoExit -File "' + $PSCommandPath + '" -Mode ' + $Mode
    if ($ReportTarget -or $ReportId) {
        if (-not $LoginUser) { $LoginUser = $env:USERNAME }
        foreach ($value in @($LoginUser, $ReportTarget, $ReportId)) {
            if ($value -match '["\r\n]') { throw 'Invalid setup argument.' }
        }
        $arguments += ' -LoginUser "' + $LoginUser + '" -ReportTarget "' + $ReportTarget + '" -ReportId "' + $ReportId + '"'
    }
    Start-Process -FilePath powershell.exe -Verb RunAs -ArgumentList $arguments -ErrorAction Stop | Out-Null
    Write-Host 'Administrator window opened. Approve UAC and read the setup result there.'
    return
}

if (-not $sshOnly) {
    $tailscale = $null
    Invoke-SetupStep 'Tailscale installed and service running' {
        $script:tailscale = Find-Tailscale
        Enable-Service 'Tailscale'
    }
    if ($tailscale) {
        Invoke-SetupStep 'Tailscale unattended mode' {
            $state = & $tailscale status --json | ConvertFrom-Json
            if ($state.BackendState -ne 'Running') { throw 'Sign in to Tailscale before enabling unattended mode.' }
            $output = & $tailscale set --unattended=true 2>&1
            if ($LASTEXITCODE -ne 0) { throw ($output | Out-String).Trim() }
            $enabled = (& $tailscale get unattended | Out-String).Trim()
            if ($enabled -ne 'true') { throw 'Unattended mode was not enabled.' }
        }
        Invoke-SetupStep 'Tailscale service recovery' { Enable-Recovery 'Tailscale' }
    }

    Invoke-SetupStep 'Remote Desktop enabled' {
        $edition = (Get-ItemProperty -Path 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion' -Name EditionID -ErrorAction Stop).EditionID
        if ($edition -like 'Core*') { throw 'Windows Home cannot act as an RDP host. Use Windows Pro or Server.' }
        $policy = Get-ItemProperty -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\Terminal Services' -Name fDenyTSConnections -ErrorAction SilentlyContinue
        if ($policy -and $policy.fDenyTSConnections -eq 1) { throw 'Group Policy blocks RDP. Change that policy first.' }
        Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server' -Name fDenyTSConnections -Value 0 -ErrorAction Stop
        Enable-Service 'TermService'
    }
    Invoke-SetupStep 'RDP firewall access from Tailscale' { Enable-TailnetFirewallRule 'Srvx-Tailscale-RDP-In-TCP' 3389 }
    Invoke-SetupStep 'Remote Desktop service recovery' { Enable-Recovery 'TermService' }
}

$restartNeeded = $false
Invoke-SetupStep 'OpenSSH Server setup' {
    $capability = Get-WindowsCapability -Online -Name 'OpenSSH.Server~~~~0.0.1.0' -ErrorAction Stop
    if ($capability.State -ne 'Installed') {
        $result = Add-WindowsCapability -Online -Name 'OpenSSH.Server~~~~0.0.1.0' -ErrorAction Stop
        if ($result.RestartNeeded) {
            $script:restartNeeded = $true
            throw 'OpenSSH installation requires a restart. Run this script again afterwards.'
        }
    }
    Enable-Service 'sshd'
}
if ($sshOnly -and -not $restartNeeded -and (Get-Service -Name sshd -ErrorAction SilentlyContinue)) {
    Invoke-SetupStep 'OpenSSH firewall rule' {
        $rule = Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue
        if ($rule) { Enable-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction Stop }
        else { New-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -DisplayName 'OpenSSH Server (sshd)' -Enabled True -Direction Inbound -Protocol TCP -Action Allow -LocalPort 22 -ErrorAction Stop | Out-Null }
    }
}
if (-not $sshOnly -and -not $restartNeeded -and (Get-Service -Name sshd -ErrorAction SilentlyContinue)) {
    $tailnetSshRuleReady = $false
    Invoke-SetupStep 'SSH firewall access from Tailscale' {
        Enable-TailnetFirewallRule 'Srvx-Tailscale-SSH-In-TCP' 22
        $script:tailnetSshRuleReady = $true
    }
    if ($tailnetSshRuleReady) {
        Invoke-SetupStep 'Disable unrestricted OpenSSH firewall rule' {
            $rule = Get-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction SilentlyContinue
            if ($rule -and $rule.Enabled -eq 'True') {
                Disable-NetFirewallRule -Name 'OpenSSH-Server-In-TCP' -ErrorAction Stop
            }
        }
    }
    Invoke-SetupStep 'OpenSSH service recovery' { Enable-Recovery 'sshd' }
}

if ($sshOnly) {
    if ($issues.Count -gt 0) {
        foreach ($issue in $issues) { Write-Host (' - ' + $issue) }
        throw 'OpenSSH setup did not complete.'
    }
    Write-Host ('OpenSSH Server: ' + (Get-Service sshd).Status)
    Send-UserReport
    return
}

Invoke-SetupStep 'No sleep, hibernation, or lid-close sleep while on AC power' {
    $output = & powercfg.exe /change standby-timeout-ac 0 2>&1
    if ($LASTEXITCODE -ne 0) { throw ($output | Out-String).Trim() }
    $output = & powercfg.exe /change hibernate-timeout-ac 0 2>&1
    if ($LASTEXITCODE -ne 0) { throw ($output | Out-String).Trim() }
    $lidOut = & powercfg.exe /setacvalueindex SCHEME_CURRENT SUB_BUTTONS LIDACTION 0 2>&1
    if ($LASTEXITCODE -eq 0) {
        $null = & powercfg.exe /setactive SCHEME_CURRENT 2>&1
    } else {
        Write-Warning ('Could not set lid-close action (may be a desktop/VM): ' + ($lidOut | Out-String).Trim())
    }
}

Invoke-SetupStep 'Disable Fast Startup (Hiberboot)' {
    $powerKey = 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power'
    if (-not (Test-Path -LiteralPath $powerKey)) { New-Item -Path $powerKey -Force | Out-Null }
    Set-ItemProperty -Path $powerKey -Name HiberbootEnabled -Value 0 -Type DWord -ErrorAction Stop
}

Invoke-SetupStep 'Disable network adapter power saving' {
    $adapters = @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object {
        $_.Status -eq 'Up' -and $_.InterfaceDescription -notmatch 'Tailscale|Loopback|Teredo|ISATAP|6to4|WAN Miniport|Pseudo|Kernel Debug'
    })
    $guids = @($adapters | Where-Object { $_.InterfaceGuid } | ForEach-Object { $_.InterfaceGuid.ToLowerInvariant() })
    foreach ($nic in $adapters) {
        try {
            $pm = Get-NetAdapterPowerManagement -Name $nic.Name -ErrorAction SilentlyContinue
            if ($pm -and $pm.AllowComputerToTurnOffDevice -eq 'Enabled') {
                Set-NetAdapterPowerManagement -Name $nic.Name -AllowComputerToTurnOffDevice Disabled -NoRestart -ErrorAction SilentlyContinue
            }
        } catch {}
    }
    $nicClass = 'HKLM:\SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}'
    if (Test-Path -LiteralPath $nicClass) {
        foreach ($sub in @(Get-ChildItem -LiteralPath $nicClass -ErrorAction SilentlyContinue)) {
            if ($sub.PSChildName -notmatch '^\d{4}$') { continue }
            $props = Get-ItemProperty -LiteralPath $sub.PSPath -ErrorAction SilentlyContinue
            if (-not $props -or -not ($props.PSObject.Properties['NetCfgInstanceId'])) { continue }
            $id = [string]$props.NetCfgInstanceId
            if ($guids -contains $id.ToLowerInvariant()) {
                $cur = if ($props.PSObject.Properties['PnPCapabilities']) { [int]$props.PnPCapabilities } else { 0 }
                Set-ItemProperty -LiteralPath $sub.PSPath -Name PnPCapabilities -Value ($cur -bor 16) -Type DWord -ErrorAction SilentlyContinue
            }
        }
    }
}

Invoke-SetupStep 'Prevent Windows Update auto-reboot with logged-on users' {
    $wuAuKey = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU'
    if (-not (Test-Path -LiteralPath $wuAuKey)) { New-Item -Path $wuAuKey -Force | Out-Null }
    Set-ItemProperty -Path $wuAuKey -Name NoAutoRebootWithLoggedOnUsers -Value 1 -Type DWord -ErrorAction Stop
}

Invoke-SetupStep 'Service watchdog every 5 minutes' {
    $code = 'foreach ($name in @("Tailscale","TermService","sshd")) { $service = Get-Service -Name $name -ErrorAction SilentlyContinue; if ($service -and $service.Status -ne "Running") { Start-Service -Name $name -ErrorAction SilentlyContinue } }'
    $encoded = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($code))
    $action = New-ScheduledTaskAction -Execute (Join-Path $PSHOME 'powershell.exe') -Argument ('-NoProfile -NonInteractive -EncodedCommand ' + $encoded)
    $trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 5)
    $trigger.Repetition.StopAtDurationEnd = $false
    $settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -ExecutionTimeLimit (New-TimeSpan -Minutes 2) -MultipleInstances IgnoreNew
    $taskPrincipal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
    Register-ScheduledTask -TaskName 'srvx-remote-access-watchdog' -Action $action -Trigger $trigger -Settings $settings -Principal $taskPrincipal -Force -ErrorAction Stop | Out-Null
}

Show-Status
if ($restartNeeded) { Write-Host 'Restart Windows, then run this script again to finish OpenSSH setup.' }
if ((Get-Service -Name sshd -ErrorAction SilentlyContinue).Status -eq 'Running') { Send-UserReport }
if ($issues.Count -gt 0) {
    Write-Host ('Setup finished with {0} issue(s):' -f $issues.Count)
    foreach ($issue in $issues) { Write-Host (' - ' + $issue) }
    throw 'Remote access setup did not complete. Resolve the issues above and run it again.'
}
Write-Host 'Remote access setup completed. Verify Tailscale, RDP and SSH from another PC after a reboot.'
