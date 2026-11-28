# Offline unit and validation tests for srvx windows-region.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$cmdDir = Join-Path $root 'commands\windows-region'

. (Join-Path $cmdDir 'profiles.ps1')

# 1. Validate command metadata and aliases
$metaScript = Join-Path $root 'shared\command_meta.ps1'
$validateOut = & $metaScript -Root $root -Action validate
if ($LASTEXITCODE -ne 0) { throw "command_meta validate failed: $validateOut" }

foreach ($alias in @('windows-region', 'region', 'set-region')) {
    $resolved = & $metaScript -Root $root -Action resolve -Name $alias
    if ($LASTEXITCODE -ne 0 -or $resolved -ne 'windows-region') {
        throw "Failed to resolve alias '$alias' -> '$resolved'"
    }
}

# 2. Validate every preset profile and internal fingerprint consistency matrix
$presets = Get-SrvxRegionPresets
if ($presets.Count -lt 10) { throw 'Expected at least 10 region presets.' }
foreach ($p in $presets) {
    $resolved = Resolve-SrvxRegionProfile -RegionCode $p.Code
    if ($resolved.GeoId -eq 203) { throw "Preset $($p.Code) must not use Russian GeoID 203." }
    if ($resolved.Culture -match '^ru(?:-|$)' -or $resolved.SystemLocale -match '^ru(?:-|$)') {
        throw "Preset $($p.Code) must not use ru culture."
    }
    if ($resolved.DnsV4.Count -lt 1) { throw "Preset $($p.Code) missing DNSv4." }
    if ([string]::IsNullOrWhiteSpace($resolved.DialCode) -or ($resolved.DialCode -eq '7' -and $resolved.Code -ne 'KZ')) {
        throw "Preset $($p.Code) has invalid DialCode '$($resolved.DialCode)'."
    }
    $ri = New-Object System.Globalization.RegionInfo $resolved.Culture
    if ($ri.GeoId -ne $resolved.GeoId) {
        throw "Preset $($p.Code) GeoId mismatch: profile=$($resolved.GeoId), RegionInfo=$($ri.GeoId)"
    }
    $ci = [System.Globalization.CultureInfo]::GetCultureInfo($resolved.Culture)
    if ($ci.ThreeLetterWindowsLanguageName -eq 'RUS') {
        throw "Preset $($p.Code) has RUS language code."
    }
    $tipLcid = ($resolved.KeyboardTip -split ':')[0]
    $inputCi = [System.Globalization.CultureInfo]::GetCultureInfo($resolved.InputLanguage)
    if ($tipLcid.ToLowerInvariant() -ne $inputCi.LCID.ToString('x4')) {
        throw "Preset $($p.Code) KeyboardTip LCID ($tipLcid) mismatches InputLanguage ($($resolved.InputLanguage))."
    }
}

# 3. Validate custom overrides and negative checks
$custom = Resolve-SrvxRegionProfile -RegionCode 'DE' -Overrides @{
    DnsProvider  = 'Quad9'
    DisableIPv6  = $true
    ComputerName = 'WS-DE-01'
    Reboot       = $true
}
if ($custom.DnsProvider -ne 'Quad9' -or $custom.DnsV4[0] -ne '9.9.9.9') { throw 'DnsProvider override failed.' }
if (-not $custom.DisableIPv6 -or -not $custom.Reboot -or $custom.ComputerName -ne 'WS-DE-01') { throw 'Boolean/ComputerName override failed.' }

$customDns = Resolve-SrvxRegionProfile -RegionCode 'US' -Overrides @{ DnsV4 = @('8.8.8.8', '1.1.1.1') }
if ($customDns.DnsProvider -ne 'Custom' -or $customDns.DnsV4[0] -ne '8.8.8.8') { throw 'Custom DnsV4 override failed.' }

# 3b. Validate GeoIP auto-resolution (Georgia GE, US West Coast, and un-presetted country RO)
$geoGe = Resolve-SrvxRegionProfileFromGeo -GeoInfo ([pscustomobject]@{
    Query = '185.10.10.10'; CountryCode = 'GE'; Country = 'Georgia'; City = 'Tbilisi'; TimeZone = 'Asia/Tbilisi'; OffsetSeconds = 14400
})
if ($geoGe.Code -ne 'GE' -or $geoGe.GeoId -ne 88 -or $geoGe.TimeZone -ne 'Georgian Standard Time' -or $geoGe.Culture -ne 'ka-GE') {
    throw 'GeoIP auto-resolution for GE failed.'
}

$geoUsWest = Resolve-SrvxRegionProfileFromGeo -GeoInfo ([pscustomobject]@{
    Query = '23.1.1.1'; CountryCode = 'US'; Country = 'United States'; City = 'Los Angeles'; TimeZone = 'America/Los_Angeles'; OffsetSeconds = -28800
})
if ($geoUsWest.Code -ne 'US' -or $geoUsWest.TimeZone -ne 'Pacific Standard Time') {
    throw "GeoIP auto-resolution should align US West Coast timezone, got '$($geoUsWest.TimeZone)'."
}

$geoRo = Resolve-SrvxRegionProfileFromGeo -GeoInfo ([pscustomobject]@{
    Query = '86.120.1.1'; CountryCode = 'RO'; Country = 'Romania'; City = 'Bucharest'; TimeZone = 'Europe/Bucharest'; OffsetSeconds = 7200
})
if ($geoRo.Code -ne 'RO' -or $geoRo.GeoId -ne 200 -or $geoRo.TimeZone -ne 'GTB Standard Time') {
    throw 'Dynamic GeoIP auto-resolution for RO failed.'
}

$geoRuRejected = $false
try {
    $null = Resolve-SrvxRegionProfileFromGeo -GeoInfo ([pscustomobject]@{ Query = '1.2.3.4'; CountryCode = 'RU'; TimeZone = 'Europe/Moscow'; OffsetSeconds = 10800 })
} catch { $geoRuRejected = $true }
if (-not $geoRuRejected) { throw 'GeoIP auto-resolution must reject RU external IP.' }

foreach ($badCase in @(
    @{ Name = 'ru culture'; Region = 'US'; Over = @{ Culture = 'ru-RU' } },
    @{ Name = 'ru system locale'; Region = 'US'; Over = @{ SystemLocale = 'ru-RU' } },
    @{ Name = 'bad geoid'; Region = 'US'; Over = @{ GeoId = '0' } },
    @{ Name = 'bad timezone'; Region = 'US'; Over = @{ TimeZone = 'Mars Standard Time' } },
    @{ Name = 'bad dns'; Region = 'US'; Over = @{ DnsV4 = @('999.999.1.1') } },
    @{ Name = 'bad hostname'; Region = 'US'; Over = @{ ComputerName = 'TOO-LONG-HOSTNAME-123' } }
)) {
    $threw = $false
    try {
        $null = Resolve-SrvxRegionProfile -RegionCode $badCase.Region -Overrides $badCase.Over
    } catch {
        $threw = $true
    }
    if (-not $threw) { throw "Expected validation failure for: $($badCase.Name)" }
}

# 4. Validate remote/configure.ps1 body is pure ASCII (allowing optional UTF-8 BOM) and parses cleanly
$remotePath = Join-Path $cmdDir 'remote\configure.ps1'
$remoteBytes = [IO.File]::ReadAllBytes($remotePath)
$startIdx = 0
if ($remoteBytes.Length -ge 3 -and $remoteBytes[0] -eq 239 -and $remoteBytes[1] -eq 187 -and $remoteBytes[2] -eq 191) {
    $startIdx = 3
}
for ($idx = $startIdx; $idx -lt $remoteBytes.Length; $idx++) {
    if ($remoteBytes[$idx] -gt 127) { throw "remote/configure.ps1 contains non-ASCII byte $($remoteBytes[$idx]) at offset $idx" }
}
$tokens = $null
$parseErrors = $null
$remoteAst = [System.Management.Automation.Language.Parser]::ParseFile($remotePath, [ref]$tokens, [ref]$parseErrors)
if ($parseErrors -and $parseErrors.Count -gt 0) {
    throw "Syntax error in remote/configure.ps1: $($parseErrors[0].Message)"
}

# The HKU registry drive must survive the helper function's return. The audit
# and Welcome screen configuration both use it after Ensure-HkuDefaultMounted.
$hkuDefinition = $remoteAst.FindAll({ param($node)
    $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Ensure-HkuDefaultMounted'
}, $true) | Select-Object -First 1
if (-not $hkuDefinition) { throw 'Ensure-HkuDefaultMounted function missing.' }
. ([scriptblock]::Create($hkuDefinition.Extent.Text))
if (Get-PSDrive -Name HKU -ErrorAction SilentlyContinue) { Remove-PSDrive -Name HKU -Force }
Ensure-HkuDefaultMounted
if (-not (Test-Path -LiteralPath 'HKU:\.DEFAULT\Control Panel\International')) {
    throw 'HKU drive disappeared when Ensure-HkuDefaultMounted returned.'
}
Remove-PSDrive -Name HKU -Force

# Basic typing does not prove that a Windows display language pack is installed.
foreach ($name in @('Get-InstalledUiLanguages', 'Test-LanguageInstalled', 'Test-BasicTypingInstalled')) {
    $definition = $remoteAst.FindAll({ param($node)
        $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq $name
    }, $true) | Select-Object -First 1
    if (-not $definition) { throw "$name function missing." }
    . ([scriptblock]::Create($definition.Extent.Text))
}
function Get-InstalledLanguage {
    $script:installedLanguageCalls++
    [pscustomobject]@{ LanguageId = 'ka-GE'; LanguageFeatures = @('BasicTyping') }
}
$script:installedLanguageCalls = 0
$installedTags = @(Get-InstalledUiLanguages)
if ($script:installedLanguageCalls -ne 0) {
    throw 'Get-InstalledUiLanguages must not treat BasicTyping as a display language pack.'
}
if (-not (Test-BasicTypingInstalled -Tag 'ka-GE')) {
    throw 'Installed BasicTyping for ka-GE was not recognized.'
}
Remove-Item Function:\Get-InstalledLanguage

$runPath = Join-Path $cmdDir 'run.ps1'
$null = [System.Management.Automation.Language.Parser]::ParseFile($runPath, [ref]$tokens, [ref]$parseErrors)
if ($parseErrors -and $parseErrors.Count -gt 0) {
    throw "Syntax error in run.ps1: $($parseErrors[0].Message)"
}

# 5. Verify --help runs cleanly without config
$helpOut = (& powershell.exe -NoProfile -ExecutionPolicy Bypass -File $runPath --help | Out-String)
if ($LASTEXITCODE -ne 0 -or $helpOut -notmatch 'srvx windows-region' -or $helpOut -notmatch '--physical') {
    throw "run.ps1 --help failed (exit=$LASTEXITCODE)."
}

# 6. Verify read-only -CheckOnly audit executes cleanly locally
$auditOut = (& powershell.exe -NoProfile -ExecutionPolicy Bypass -File $remotePath -CheckOnly | Out-String)
if ($LASTEXITCODE -ne 0 -or $auditOut -notmatch 'REGIONAL FINGERPRINT AUDIT') {
    throw "remote/configure.ps1 -CheckOnly failed (exit=$LASTEXITCODE)."
}

# 7. Verify Base64 payload invocation path matches what run.ps1 sends over SSH (including CheckOnly without Culture)
$testProfile = Resolve-SrvxRegionProfile -RegionCode 'US' -Overrides @{ CheckOnly = $true }
$pJson = $testProfile | ConvertTo-Json -Depth 5 -Compress
$pB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($pJson))
$b64Out = (& powershell.exe -NoProfile -ExecutionPolicy Bypass -File $remotePath -ParamsBase64 $pB64 | Out-String)
if ($LASTEXITCODE -ne 0 -or $b64Out -notmatch 'REGIONAL FINGERPRINT AUDIT') {
    throw "remote/configure.ps1 -ParamsBase64 failed (exit=$LASTEXITCODE)."
}

# 7a2. Verify GeoIP Base64 marker decoder handles ANSI escapes & wrapped lines
$sampleGeoJson = '{"Source":"ipwho.is","Query":"203.0.113.10","CountryCode":"GE","Country":"Georgia","City":"Batumi","TimeZone":"Asia/Tbilisi","OffsetSeconds":14400,"Isp":"Example ISP"}'
$sampleGeoB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($sampleGeoJson))
$esc = [string][char]27
$wrappedGeo = @("${esc}[?25lSRVX_GEO_B64_START", $sampleGeoB64.Substring(0, 40), $sampleGeoB64.Substring(40), "SRVX_GEO_B64_END${esc}[0m")
$cleanGeoText = ($wrappedGeo | ForEach-Object { ([string]$_) -replace '\x1b\[[0-9;?]*[A-Za-z]', '' }) -join "`n"
if ($cleanGeoText -notmatch 'SRVX_GEO_B64_START([\s\S]*?)SRVX_GEO_B64_END') { throw 'Geo marker regex failed.' }
$decodedGeo = ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String(($Matches[1] -replace '\s', ''))) | ConvertFrom-Json)
if ($decodedGeo.CountryCode -ne 'GE' -or $decodedGeo.Query -ne '203.0.113.10') { throw 'Decoded Geo marker mismatch.' }

# 7a. Verify Invoke-RemoteViaSsh never collapses -n/-p into "-n-p"
$transportSrc = [IO.File]::ReadAllText((Join-Path $root 'shared\ssh\windows_transport.ps1'), [Text.Encoding]::UTF8)
$transportStart = $transportSrc.IndexOf('function Get-SshPasswordFromFile')
$transportEnd = $transportSrc.IndexOf("if (`$Action -eq 'RunFile')")
if ($transportStart -lt 0 -or $transportEnd -le $transportStart) { throw 'Shared SSH transport functions missing.' }
$transportFuncs = $transportSrc.Substring($transportStart, $transportEnd - $transportStart)
$sshCheckSb = [scriptblock]::Create($transportFuncs + @'
$script:cachedSshPassword = 'dummy'
$res = Invoke-RemoteViaSsh -Server '127.0.0.1' -Port 22 -User 'PC' -SshKey '' -PasswordFile '' -RemoteCommand 'whoami' -CaptureOutput
return $res
'@)
$sshCheckOut = (& $sshCheckSb 2>&1 | Out-String)
if ($sshCheckOut -match 'unknown option') {
    throw "ssh.exe argument assembly regression: $sshCheckOut"
}

# Verify SCP uses its own port flag and a single remote destination argument.
$scpCheckSb = [scriptblock]::Create($transportFuncs + @'
$script:cachedSshPassword = 'dummy'
function Invoke-SshProcess {
    param([string]$SshExePath, [string[]]$ArgList, [switch]$CaptureOutput)
    $script:seenExe = $SshExePath
    $script:seenArgs = @($ArgList)
    return @{ ExitCode = 0; Output = @() }
}
$res = Invoke-RemoteViaSsh -Server '127.0.0.1' -Port 22 -User 'PC' -SshKey '' -PasswordFile '' -LocalFile 'C:\a b\configure.ps1' -RemoteFile 'srvx-region-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.ps1' -CaptureOutput
if ($res.Status -ne 'Success') { throw 'Mock SCP call failed.' }
return [pscustomobject]@{ Exe = $script:seenExe; Args = $script:seenArgs }
'@)
$scpCheck = & $scpCheckSb
if ((Split-Path -Leaf $scpCheck.Exe) -ne 'scp.exe' -or $scpCheck.Args[0] -ne '-P' -or $scpCheck.Args[1] -ne '22' -or
    $scpCheck.Args -contains '-n' -or $scpCheck.Args[-2] -ne 'C:\a b\configure.ps1' -or
    $scpCheck.Args[-1] -ne 'PC@127.0.0.1:srvx-region-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.ps1') {
    throw 'SCP argument assembly failed.'
}

# 7b. Verify index.bat has CRLF line endings and runs cleanly in cmd.exe
$indexBatPath = Join-Path $cmdDir 'index.bat'
$indexBatBytes = [IO.File]::ReadAllBytes($indexBatPath)
$indexBatText = [Text.Encoding]::UTF8.GetString($indexBatBytes)
if ($indexBatText -notmatch "`r`n") {
    throw 'commands/windows-region/index.bat must use CRLF line endings.'
}

$tmpBatProj = Join-Path $env:TEMP ('srvx-bat-win-' + [guid]::NewGuid().ToString('N'))
$origProjBat = $env:PROJECT_DIR
try {
    New-Item -ItemType Directory -Path $tmpBatProj -Force | Out-Null
    [IO.File]::WriteAllText((Join-Path $tmpBatProj 'config.bat'), "@echo off`r`nset `"SERVER=100.64.0.10`"`r`nset `"SERVER_OS=windows`"`r`nset `"TAILSCALE=0`"`r`nset `"USER=Admin`"`r`n", [Text.Encoding]::ASCII)
    $env:PROJECT_DIR = $tmpBatProj
    $batOut = ("0`r`n`r`n" | cmd.exe /c "`"$indexBatPath`"" 2>&1 | Out-String)
    if ($LASTEXITCODE -ne 0 -or $batOut -notmatch 'srvx') {
        throw "index.bat cmd.exe execution failed (exit=$LASTEXITCODE): $batOut"
    }
    $srvxBatPath = Join-Path $root 'srvx.bat'
    $srvxOut = ("0`r`n`r`n" | cmd.exe /c "`"$srvxBatPath`" windows-region" 2>&1 | Out-String)
    if ($LASTEXITCODE -ne 0 -or $srvxOut -notmatch 'srvx' -or $srvxOut -match 'Неизвестный код региона') {
        throw "srvx.bat windows-region routing failed (exit=$LASTEXITCODE): $srvxOut"
    }
    $srvxRegionOut = ("0`r`n`r`n" | cmd.exe /c "`"$srvxBatPath`" region" 2>&1 | Out-String)
    if ($LASTEXITCODE -ne 0 -or $srvxRegionOut -notmatch 'srvx' -or $srvxRegionOut -match 'Неизвестный код региона') {
        throw "srvx.bat region alias routing failed (exit=$LASTEXITCODE): $srvxRegionOut"
    }
} finally {
    $env:PROJECT_DIR = $origProjBat
    Remove-Item -LiteralPath $tmpBatProj -Recurse -Force -ErrorAction SilentlyContinue
}

# 8. Verify menu visibility for windows vs linux configs
$tmpWin = Join-Path $env:TEMP ('srvx-menu-win-' + [guid]::NewGuid().ToString('N'))
$tmpLin = Join-Path $env:TEMP ('srvx-menu-lin-' + [guid]::NewGuid().ToString('N'))
$origProjectDir = $env:PROJECT_DIR
try {
    New-Item -ItemType Directory -Path $tmpWin -Force | Out-Null
    New-Item -ItemType Directory -Path $tmpLin -Force | Out-Null
    [IO.File]::WriteAllText((Join-Path $tmpWin 'config.bat'), "@echo off`r`nset `"SERVER=100.64.0.10`"`r`nset `"SERVER_OS=windows`"`r`n", [Text.Encoding]::ASCII)
    [IO.File]::WriteAllText((Join-Path $tmpLin 'config.bat'), "@echo off`r`nset `"SERVER=100.64.0.11`"`r`nset `"SERVER_OS=linux`"`r`nset `"USER=root`"`r`n", [Text.Encoding]::ASCII)

    $env:PROJECT_DIR = $tmpWin
    $winMenu = (& $metaScript -Root $root -Action menu | Out-String)
    if ($winMenu -notmatch '\twindows-region\t') { throw 'windows-region missing from Windows menu.' }

    $env:PROJECT_DIR = $tmpLin
    $linMenu = (& $metaScript -Root $root -Action menu | Out-String)
    if ($linMenu -match '\twindows-region\t') { throw 'windows-region must not appear in Linux menu.' }
} finally {
    $env:PROJECT_DIR = $origProjectDir
    Remove-Item -LiteralPath $tmpWin -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $tmpLin -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Output 'WINDOWS_REGION_TESTS=OK'
