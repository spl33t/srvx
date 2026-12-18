#Requires -Version 5.0
<#
.SYNOPSIS
  Remote Windows region switch, localization, network hygiene,
  privacy/anti-leak hardening, and regional fingerprint audit.
  Designed to run via srvx (SSH or WinRM) with pure ASCII source/output.
#>
param(
    [string]$ParamsBase64 = '',
    [string]$ProfileJson = '',
    [switch]$CheckOnly,
    [switch]$ProbeGeoJson
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

function Get-RemoteGeoIpInfo {
    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    } catch {}

    $providers = @(
        @{
            Name = 'ipwho.is'
            Url  = 'https://ipwho.is/'
            Map  = {
                param($d)
                if (-not $d -or -not $d.success) { return $null }
                return [pscustomobject]@{
                    Source        = 'ipwho.is'
                    Query         = [string]$d.ip
                    CountryCode   = ([string]$d.country_code).ToUpperInvariant()
                    Country       = [string]$d.country
                    Region        = [string]$d.region
                    City          = [string]$d.city
                    TimeZone      = [string]$d.timezone.id
                    OffsetSeconds = [int]$d.timezone.offset
                    Isp           = [string]$d.connection.isp
                    Proxy         = $false
                    Hosting       = $false
                }
            }
        }
        @{
            Name = 'ip-api'
            Url  = 'http://ip-api.com/json/?fields=status,countryCode,country,city,regionName,timezone,offset,isp,proxy,hosting,query'
            Map  = {
                param($d)
                if (-not $d -or $d.status -ne 'success') { return $null }
                return [pscustomobject]@{
                    Source        = 'ip-api'
                    Query         = [string]$d.query
                    CountryCode   = ([string]$d.countryCode).ToUpperInvariant()
                    Country       = [string]$d.country
                    Region        = [string]$d.regionName
                    City          = [string]$d.city
                    TimeZone      = [string]$d.timezone
                    OffsetSeconds = [int]$d.offset
                    Isp           = [string]$d.isp
                    Proxy         = [bool]$d.proxy
                    Hosting       = [bool]$d.hosting
                }
            }
        }
        @{
            Name = 'ipapi.co'
            Url  = 'https://ipapi.co/json/'
            Map  = {
                param($d)
                if (-not $d -or -not $d.country_code) { return $null }
                $offSec = 0
                if ($d.utc_offset -match '^([+-])(\d{2})(\d{2})$') {
                    $sign = if ($Matches[1] -eq '-') { -1 } else { 1 }
                    $offSec = $sign * (([int]$Matches[2] * 3600) + ([int]$Matches[3] * 60))
                }
                return [pscustomobject]@{
                    Source        = 'ipapi.co'
                    Query         = [string]$d.ip
                    CountryCode   = ([string]$d.country_code).ToUpperInvariant()
                    Country       = [string]$d.country_name
                    Region        = [string]$d.region
                    City          = [string]$d.city
                    TimeZone      = [string]$d.timezone
                    OffsetSeconds = $offSec
                    Isp           = [string]$d.org
                    Proxy         = $false
                    Hosting       = $false
                }
            }
        }
    )

    $results = New-Object System.Collections.Generic.List[object]
    foreach ($p in $providers) {
        try {
            $req = [System.Net.HttpWebRequest]::Create($p.Url)
            $req.Method = 'GET'
            $req.Timeout = 4000
            $req.ReadWriteTimeout = 4000
            $req.UserAgent = 'curl/8.0'
            $resp = $req.GetResponse()
            try {
                $sr = New-Object System.IO.StreamReader($resp.GetResponseStream(), [Text.Encoding]::UTF8)
                $content = $sr.ReadToEnd()
                $sr.Dispose()
            } finally {
                $resp.Close()
            }
            $obj = $content | ConvertFrom-Json
            $mapped = & $p.Map $obj
            if ($mapped -and $mapped.CountryCode) { $results.Add($mapped) }
        } catch {
            continue
        }
    }
    if ($results.Count -eq 0) { return $null }

    # Pick majority CountryCode across providers (tie -> first valid result)
    $winnerCode = ($results | Group-Object -Property CountryCode | Sort-Object -Property Count -Descending | Select-Object -First 1).Name
    $chosen = $results | Where-Object { $_.CountryCode -eq $winnerCode } | Select-Object -First 1
    $sourcesSummary = @($results | ForEach-Object { "{0}:{1}({2})" -f $_.Source, $_.CountryCode, $_.Query })
    $chosen | Add-Member -NotePropertyName 'Sources' -NotePropertyValue ($sourcesSummary -join '; ') -Force
    return $chosen
}

function Write-SrvxGeoMarkers($GeoObj) {
    $geoJson = $GeoObj | ConvertTo-Json -Compress
    $geoB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($geoJson))
    Write-Output 'SRVX_GEO_B64_START'
    for ($i = 0; $i -lt $geoB64.Length; $i += 60) {
        Write-Output $geoB64.Substring($i, [Math]::Min(60, $geoB64.Length - $i))
    }
    Write-Output 'SRVX_GEO_B64_END'
}

if ($ProbeGeoJson) {
    $geoInfo = Get-RemoteGeoIpInfo
    if ($null -eq $geoInfo) {
        throw 'Failed to detect external GeoIP on remote Windows host.'
    }
    Write-SrvxGeoMarkers $geoInfo
    return
}

# Decode structured parameters when invoked via Base64 wrapper (SSH/WinRM safe across codepages)
$cfg = $null
if (-not [string]::IsNullOrWhiteSpace($ParamsBase64)) {
    $decodedJson = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($ParamsBase64))
    $cfg = $decodedJson | ConvertFrom-Json
} elseif (-not [string]::IsNullOrWhiteSpace($ProfileJson)) {
    $cfg = $ProfileJson | ConvertFrom-Json
} else {
    $cfg = [pscustomobject]@{
        Code                = ''
        Label               = ''
        Culture             = ''
        UILanguage          = ''
        SystemLocale        = ''
        GeoId               = 0
        TimeZone            = ''
        InputLanguage       = ''
        KeyboardTip         = ''
        KeyboardKlid        = ''
        KeepEnUsFallback    = $false
        NtpServers          = ''
        DnsProvider         = ''
        DnsV4               = @()
        DnsV6               = @()
        ComputerName        = ''
        DisableIPv6         = $false
        SkipLanguageInstall = $false
        KeepRuLanguagePack  = $false
        SkipNetworkHygiene  = $false
        SkipPrivacy         = $false
        Reboot              = $false
        CheckOnly           = [bool]$CheckOnly
        ProbeGeoOnly        = $false
    }
}

if ($cfg.PSObject.Properties['ProbeGeoOnly'] -and [bool]$cfg.ProbeGeoOnly) {
    $geoInfo = Get-RemoteGeoIpInfo
    if ($null -eq $geoInfo) {
        throw 'Failed to detect external GeoIP on remote Windows host.'
    }
    Write-SrvxGeoMarkers $geoInfo
    return
}

$isCheckOnly = [bool]$CheckOnly -or ([bool]($cfg.PSObject.Properties['CheckOnly'] -and $cfg.CheckOnly))
$issues = New-Object System.Collections.Generic.List[string]
$script:rebootRequired = $false

function Write-Section([string]$Title) {
    Write-Host ''
    Write-Host ('=== ' + $Title + ' ===')
}

function Invoke-Step([string]$Name, [scriptblock]$Action) {
    try {
        & $Action
        Write-Host ('[OK] ' + $Name)
    } catch {
        $msg = $_.Exception.Message
        $script:issues.Add($Name + ': ' + $msg)
        Write-Warning ($Name + ': ' + $msg)
    }
}

function Set-RegValue {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)]$Value,
        [ValidateSet('String', 'DWord', 'QWord', 'ExpandString', 'MultiString')][string]$Type = 'DWord'
    )
    if (-not (Test-Path -LiteralPath $Path)) {
        New-Item -Path $Path -Force | Out-Null
    }
    New-ItemProperty -Path $Path -Name $Name -Value $Value -PropertyType $Type -Force | Out-Null
}

function Get-RegValue {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Name,
        $Default = $null
    )
    try {
        if (-not (Test-Path -LiteralPath $Path)) { return $Default }
        $item = Get-ItemProperty -LiteralPath $Path -Name $Name -ErrorAction SilentlyContinue
        if ($null -eq $item -or -not $item.PSObject.Properties[$Name]) { return $Default }
        return $item.$Name
    } catch {
        return $Default
    }
}

function Ensure-HkuDefaultMounted {
    if (-not (Get-PSDrive -Name HKU -ErrorAction SilentlyContinue)) {
        New-PSDrive -Name HKU -PSProvider Registry -Root HKEY_USERS -Scope Script -ErrorAction Stop | Out-Null
    }
}

function Disable-ServiceSafe([string]$Name) {
    $svc = Get-Service -Name $Name -ErrorAction SilentlyContinue
    if (-not $svc) { return $false }
    if ($svc.Status -eq 'Running') {
        Stop-Service -Name $Name -Force -ErrorAction SilentlyContinue
    }
    Set-Service -Name $Name -StartupType Disabled -ErrorAction Stop
    return $true
}

function Get-TargetNetAdapters {
    try {
        $all = @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object {
            $_.Status -eq 'Up' -and
            $_.InterfaceDescription -notmatch 'Tailscale|WireGuard|OpenVPN|Wintun|TAP-Windows|Clash|sing-box|Cisco|Fortinet|Proton|Nord|Mullvad|Loopback|Teredo|ISATAP|6to4|WAN Miniport|Pseudo|Kernel Debug'
        })
        return $all
    } catch {
        return @()
    }
}

function Get-InstalledUiLanguages {
    $langs = New-Object System.Collections.Generic.List[string]
    try {
        $muiKey = 'HKLM:\SYSTEM\CurrentControlSet\Control\MUI\UILanguages'
        if (Test-Path -LiteralPath $muiKey) {
            foreach ($sub in @(Get-ChildItem -LiteralPath $muiKey -ErrorAction SilentlyContinue)) {
                $langs.Add($sub.PSChildName)
            }
        }
    } catch {}
    return @($langs | Select-Object -Unique)
}

function Test-BasicTypingInstalled([string]$Tag) {
    if ([string]::IsNullOrWhiteSpace($Tag)) { return $false }
    if (Get-Command Get-InstalledLanguage -ErrorAction SilentlyContinue) {
        try {
            foreach ($batch in @(Get-InstalledLanguage -Language $Tag -ErrorAction Stop)) {
                foreach ($language in $batch) {
                    if ([string]$language.LanguageId -ieq $Tag -and
                        @($language.LanguageFeatures) -contains 'BasicTyping') { return $true }
                }
            }
        } catch {}
    }
    try {
        foreach ($cap in @(Get-WindowsCapability -Online -Name ("Language.Basic~~~{0}*" -f $Tag) -ErrorAction Stop)) {
            if ($cap.State -eq 'Installed') { return $true }
        }
    } catch {}
    return $false
}

function Test-LanguageInstalled([string]$Tag, [string[]]$Installed) {
    if ([string]::IsNullOrWhiteSpace($Tag)) { return $false }
    foreach ($item in $Installed) {
        if ($item -ieq $Tag) { return $true }
    }
    return $false
}

function Get-AuditSummary($Target) {
    Ensure-HkuDefaultMounted
    $hasTarget = ($null -ne $Target -and $Target.PSObject.Properties['Culture'] -and -not [string]::IsNullOrWhiteSpace([string]$Target.Culture))
    $leaks = New-Object System.Collections.Generic.List[string]
    $otherProfileCount = 0

    Write-Section 'REGIONAL FINGERPRINT AUDIT'

    # The International cmdlets below inspect the SSH account. Existing profiles
    # belonging to other users are not changed by Copy-UserInternationalSettingsToSystem.
    try {
        $currentSid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $otherProfiles = @(Get-CimInstance Win32_UserProfile -Filter 'Special = FALSE' -ErrorAction Stop |
            Where-Object { $_.SID -and $_.SID -ne $currentSid })
        $otherProfileCount = $otherProfiles.Count
        if ($otherProfileCount -eq 0) {
            Write-Host '[SCOPE] Auditing current account and machine settings; no other existing user profiles found.'
        } else {
            Write-Host ('[SCOPE] Auditing current account and machine settings; {0} other existing user profile(s) are not covered.' -f $otherProfileCount)
        }
    } catch {
        Write-Host '[SCOPE] Auditing current account and machine settings; other user profiles could not be enumerated.'
    }

    # 1. Host & OS
    $os = Get-ItemProperty -Path 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion' -ErrorAction SilentlyContinue
    $osProduct = if ($os -and $os.PSObject.Properties['ProductName']) { $os.ProductName } else { 'Windows' }
    $osBuild = if ($os -and $os.PSObject.Properties['CurrentBuild']) { $os.CurrentBuild } else { '?' }
    $computerName = $env:COMPUTERNAME
    $nonAsciiHost = ($computerName -match '[^\x20-\x7E]')
    Write-Host ('[INFO] Hostname: {0} | OS: {1} (Build {2})' -f $computerName, $osProduct, $osBuild)
    if ($nonAsciiHost) {
        $leaks.Add('Hostname contains non-ASCII characters: ' + $computerName)
        Write-Host ('[LEAK] Hostname contains non-ASCII characters: ' + $computerName)
    }

    # 2. Languages & Locales
    $uiOverride = Get-WinUILanguageOverride -ErrorAction SilentlyContinue
    $uiTag = if ($uiOverride) { $uiOverride.Name } else { (Get-UICulture).Name }
    $sysPrefUi = ''
    if (Get-Command Get-SystemPreferredUILanguage -ErrorAction SilentlyContinue) {
        try { $sysPrefUi = (Get-SystemPreferredUILanguage) } catch {}
    }
    $culture = (Get-Culture).Name
    $geo = Get-WinHomeLocation
    $sysLocale = (Get-WinSystemLocale).Name
    $iCountry = [string](Get-RegValue 'HKCU:\Control Panel\International' 'iCountry' '')
    $sLang = [string](Get-RegValue 'HKCU:\Control Panel\International' 'sLanguage' '')
    $langItems = New-Object System.Collections.Generic.List[string]
    foreach ($ul in (Get-WinUserLanguageList)) {
        $tips = if ($ul.InputMethodTips) { ($ul.InputMethodTips -join ',') } else { '' }
        $langItems.Add(("{0} [{1}]" -f $ul.LanguageTag, $tips))
    }
    $langList = $langItems.ToArray()
    $installedLangs = Get-InstalledUiLanguages

    Write-Host ('[INFO] UI Language: active={0}, systemPreferred={1}, installed=[{2}]' -f $uiTag, $sysPrefUi, ($installedLangs -join ', '))
    Write-Host ('[INFO] Culture (Formats): {0} | GeoID: {1} ({2}) | SystemLocale (non-Unicode): {3} | iCountry={4} | sLanguage={5}' -f $culture, $geo.GeoId, $geo.HomeLocation, $sysLocale, $iCountry, $sLang)
    Write-Host ('[INFO] User LanguageList: {0}' -f ($langList -join '; '))
    if (Get-Command Get-InstalledLanguage -ErrorAction SilentlyContinue) {
        try {
            $inputTag = if ($hasTarget -and $Target.PSObject.Properties['InputLanguage'] -and $Target.InputLanguage) {
                [string]$Target.InputLanguage
            } else {
                [string]$culture
            }
            foreach ($batch in @(Get-InstalledLanguage -Language $inputTag -ErrorAction Stop)) {
                foreach ($language in $batch) {
                    $features = if ($language.PSObject.Properties['LanguageFeatures']) { @($language.LanguageFeatures) -join ', ' } else { 'unknown' }
                    Write-Host ('[INFO] Language components for {0}: {1}' -f $inputTag, $features)
                }
            }
            Write-Host ('[INFO] Basic typing available for {0}: {1}' -f $inputTag, (Test-BasicTypingInstalled -Tag $inputTag))
        } catch {
            Write-Host ('[WARN] Could not inspect language components for {0}: {1}' -f $Target.InputLanguage, $_.Exception.Message)
        }
    }

    if ($uiTag -match '^ru(?:-|$)' -or $sysPrefUi -match '^ru(?:-|$)') {
        $leaks.Add("Russian UI language detected (active=$uiTag, sysPref=$sysPrefUi)")
        Write-Host '[LEAK] Russian UI language is active.'
    }
    if ($culture -match '^ru(?:-|$)' -or $iCountry -eq '7' -or $sLang -eq 'RUS') {
        $leaks.Add("Russian culture/registry marker detected: culture=$culture iCountry=$iCountry sLanguage=$sLang")
        Write-Host '[LEAK] Russian user culture or iCountry/sLanguage registry marker is active.'
    }
    if ($geo.GeoId -eq 203) {
        $leaks.Add('Home location GeoID is 203 (Russia)')
        Write-Host '[LEAK] GeoID is 203 (Russia).'
    }
    if ($sysLocale -match '^ru(?:-|$)') {
        $leaks.Add("System locale (non-Unicode) is Russian: $sysLocale")
        Write-Host '[LEAK] System locale (non-Unicode) is ru-RU.'
    }
    if (@(Get-WinUserLanguageList | Where-Object { $_.LanguageTag -match '^ru(?:-|$)' -or ($_.InputMethodTips -join ',') -match '0419' }).Count -gt 0) {
        $leaks.Add('Russian language or keyboard layout present in WinUserLanguageList')
        Write-Host '[LEAK] Russian language/keyboard present in UserLanguageList.'
    }

    $defLocale = Get-RegValue 'HKU:\.DEFAULT\Control Panel\International' 'LocaleName' ''
    $defGeo = Get-RegValue 'HKU:\.DEFAULT\Control Panel\International\Geo' 'Nation' ''
    $defPreload = @()
    if (Test-Path 'HKU:\.DEFAULT\Keyboard Layout\Preload') {
        $props = Get-ItemProperty 'HKU:\.DEFAULT\Keyboard Layout\Preload' -ErrorAction SilentlyContinue
        foreach ($p in $props.PSObject.Properties) {
            if ($p.Name -match '^\d+$') { $defPreload += ($p.Name + '=' + $p.Value) }
        }
    }
    Write-Host ('[INFO] Welcome/.DEFAULT: Locale={0}, GeoID={1}, KeyboardPreload=[{2}]' -f $defLocale, $defGeo, ($defPreload -join ', '))
    if ($defLocale -match '^ru(?:-|$)' -or $defGeo -eq '203' -or ($defPreload -join ',') -match '0419') {
        $leaks.Add('Welcome screen (.DEFAULT) retains Russian locale/GeoID/keyboard')
        Write-Host '[LEAK] Welcome screen (.DEFAULT) has Russian traces.'
    }

    if ($hasTarget) {
        if ($culture -ine $Target.Culture) { Write-Host ('[MISMATCH] Culture is {0}, expected {1}' -f $culture, $Target.Culture) }
        if ($Target.PSObject.Properties['GeoId'] -and [int]$geo.GeoId -ne [int]$Target.GeoId) { Write-Host ('[MISMATCH] GeoID is {0}, expected {1}' -f $geo.GeoId, $Target.GeoId) }
        if ($Target.PSObject.Properties['SystemLocale'] -and $sysLocale -ine $Target.SystemLocale) { Write-Host ('[MISMATCH] SystemLocale is {0}, expected {1}' -f $sysLocale, $Target.SystemLocale) }
    }

    # 3. TimeZone & NTP
    $tz = Get-TimeZone
    $w32Status = Get-Service -Name w32time -ErrorAction SilentlyContinue
    Write-Host ('[INFO] TimeZone: {0} ({1}) | W32Time: {2}' -f $tz.Id, $tz.DisplayName, $(if ($w32Status) { $w32Status.Status } else { 'missing' }))
    if ($tz.Id -match 'Russian|Ekaterinburg|Kaliningrad|Samara|Omsk|Novosibirsk|Krasnoyarsk|Irkutsk|Yakutsk|Vladivostok|Magadan|Kamchatka|Sakhalin|Saratov|Astrakhan|Volgograd|Tomsk') {
        $leaks.Add('Russian TimeZone active: ' + $tz.Id)
        Write-Host ('[LEAK] Russian TimeZone active: ' + $tz.Id)
    }
    if ($hasTarget -and $tz.Id -ine $Target.TimeZone) {
        Write-Host ('[MISMATCH] TimeZone is {0}, expected {1}' -f $tz.Id, $Target.TimeZone)
    }

    # 4. Network & DNS Leaks
    $adapters = Get-TargetNetAdapters
    foreach ($nic in $adapters) {
        $dns = @(Get-DnsClientServerAddress -InterfaceIndex $nic.InterfaceIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue | ForEach-Object { $_.ServerAddresses })
        $dns6 = @(Get-DnsClientServerAddress -InterfaceIndex $nic.InterfaceIndex -AddressFamily IPv6 -ErrorAction SilentlyContinue | ForEach-Object { $_.ServerAddresses })
        $ip6Bind = Get-NetAdapterBinding -Name $nic.Name -ComponentID 'ms_tcpip6' -ErrorAction SilentlyContinue
        $ip6Global = @(Get-NetIPAddress -InterfaceIndex $nic.InterfaceIndex -AddressFamily IPv6 -ErrorAction SilentlyContinue | Where-Object { $_.AddressState -eq 'Preferred' -and $_.IPAddress -notmatch '^fe80:' })
        Write-Host ('[INFO] NIC "{0}": DNSv4=[{1}] DNSv6=[{2}] IPv6Enabled={3} GlobalIPv6Count={4}' -f $nic.Name, ($dns -join ','), ($dns6 -join ','), $(if ($ip6Bind) { $ip6Bind.Enabled } else { 'n/a' }), $ip6Global.Count)
        foreach ($d in $dns) {
            if ($d -match '^(77\.88\.|195\.208\.|93\.158\.|213\.180\.)') {
                $leaks.Add("Russian DNS server on $($nic.Name): $d")
                Write-Host ('[LEAK] Russian DNS server: ' + $d)
            } elseif ($d -match '^(192\.168\.|10\.|172\.(1[6-9]|2[0-9]|3[0-1])\.)') {
                Write-Host ('[WARN] Local/ISP router DNS on {0}: {1} (may leak ISP region)' -f $nic.Name, $d)
            }
        }
    }

    $llmnr = Get-RegValue 'HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient' 'EnableMulticast' 1
    $mdns = Get-RegValue 'HKLM:\SYSTEM\CurrentControlSet\Services\Dnscache\Parameters' 'EnableMDNS' 1
    $doh = Get-RegValue 'HKLM:\SYSTEM\CurrentControlSet\Services\Dnscache\Parameters' 'EnableAutoDoh' 0
    $wpad = Get-RegValue 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' 'AutoDetect' 1
    $wpadWinHttp = Get-RegValue 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Internet Settings\WinHttp' 'DisableWpad' 0
    Write-Host ('[INFO] Network hygiene: LLMNR={0} (0=off), mDNS={1} (0=off), AutoDoH={2} (2=on), IE_WPAD={3} (0=off), WinHTTP_DisableWpad={4} (1=off)' -f $llmnr, $mdns, $doh, $wpad, $wpadWinHttp)

    # 5. Location, Telemetry & Privacy
    $lfsvc = Get-Service -Name lfsvc -ErrorAction SilentlyContinue
    $locPolicy = Get-RegValue 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\LocationAndSensors' 'DisableLocation' 0
    $locConsent = Get-RegValue 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location' 'Value' 'Allow'
    $telemetry = Get-RegValue 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' 'AllowTelemetry' -1
    $diagTrack = Get-Service -Name DiagTrack -ErrorAction SilentlyContinue
    $adId = Get-RegValue 'HKCU:\Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo' 'Enabled' 1
    $syncPolicy = Get-RegValue 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync' 'DisableSettingSync' 0
    Write-Host ('[INFO] Privacy: lfsvc={0}, DisableLocation={1}, LocationConsent={2}, AllowTelemetry={3}, DiagTrack={4}, AdId={5}, DisableSettingSync={6}' -f `
        $(if ($lfsvc) { "$($lfsvc.Status)/$($lfsvc.StartType)" } else { 'missing' }), $locPolicy, $locConsent, $telemetry, `
        $(if ($diagTrack) { "$($diagTrack.Status)/$($diagTrack.StartType)" } else { 'missing' }), $adId, $syncPolicy)

    # 6. RU Software / Certs / Hosts Marker Scan (read-only)
    $hostsPath = Join-Path $env:SystemRoot 'System32\drivers\etc\hosts'
    if (Test-Path -LiteralPath $hostsPath) {
        $ruHosts = @(Get-Content -LiteralPath $hostsPath -ErrorAction SilentlyContinue | Where-Object { $_ -notmatch '^\s*#' -and $_ -match '\.(ru|su|xn--p1ai)\b|yandex|vk\.com|mail\.ru' })
        if ($ruHosts.Count -gt 0) {
            $leaks.Add("hosts file contains $($ruHosts.Count) RU domain entries")
            Write-Host ('[LEAK] hosts file contains RU entries: ' + ($ruHosts -join '; '))
        }
    }
    $ruCerts = @(Get-ChildItem -Path 'Cert:\LocalMachine\Root' -ErrorAction SilentlyContinue | Where-Object { $_.Subject -match 'Russian Trusted|MinDigit|Kaspersky|CryptoPro' })
    if ($ruCerts.Count -gt 0) {
        $leaks.Add("LocalMachine Root store contains $($ruCerts.Count) RU CA certificate(s)")
        foreach ($c in $ruCerts) { Write-Host ('[LEAK] Root CA: ' + $c.Subject) }
    }
    $ruApps = New-Object System.Collections.Generic.List[string]
    foreach ($uPath in @('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*', 'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*')) {
        foreach ($app in @(Get-ItemProperty -Path $uPath -ErrorAction SilentlyContinue)) {
            if (-not $app.PSObject.Properties['DisplayName']) { continue }
            $dn = [string]$app.DisplayName
            if ($dn -match 'Yandex|\u042F\u043D\u0434\u0435\u043A\u0441|Mail\.Ru|Kaspersky|Dr\.Web|CryptoPro|\u041A\u0440\u0438\u043F\u0442\u043E\u041F\u0440\u043E|2GIS|VK ') {
                if ($ruApps -notcontains $dn) { $ruApps.Add($dn) }
            }
        }
    }
    if ($ruApps.Count -gt 0) {
        $leaks.Add('Installed RU-marker software detected: ' + ($ruApps -join ', '))
        Write-Host ('[WARN] Detected RU-marker software (manual review): ' + ($ruApps -join ', '))
    }

    # 7. External IP Geo + TimeZone Offset + Clock Drift check (best-effort, non-fatal)
    $proxyEnabled = Get-RegValue 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' 'ProxyEnable' 0
    if ($proxyEnabled -eq 1) {
        $proxyServer = [string](Get-RegValue 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' 'ProxyServer' '')
        Write-Host ('[WARN] WinINET proxy is enabled ({0}). Browser proxy alone does not tunnel OS/UDP DNS unless VPN/TUN is active.' -f $proxyServer)
    }
    try {
        $resp = Invoke-WebRequest -Uri 'http://ip-api.com/json/?fields=status,countryCode,country,city,timezone,offset,isp,proxy,hosting,query' -UseBasicParsing -TimeoutSec 3 -ErrorAction Stop
        $geoIp = $resp.Content | ConvertFrom-Json
        if ($geoIp -and $geoIp.status -eq 'success') {
            Write-Host ('[INFO] External IP: {0} | Country: {1} ({2}) | City: {3} | IP_TZ: {4} (offset={5}s) | ISP: {6} | Proxy={7} Hosting={8}' -f $geoIp.query, $geoIp.country, $geoIp.countryCode, $geoIp.city, $geoIp.timezone, $geoIp.offset, $geoIp.isp, $geoIp.proxy, $geoIp.hosting)
            if ($geoIp.countryCode -eq 'RU') {
                $leaks.Add('External IP geolocates to RU (' + $geoIp.query + ') - use VPN or Tailscale Exit Node for target region')
                Write-Host '[LEAK] External IP geolocates to RU! Enable VPN or Tailscale Exit Node.'
            } elseif ($hasTarget -and $Target.Code -and $Target.Code -ne 'CUSTOM' -and $geoIp.countryCode -ine $Target.Code) {
                $leaks.Add("External IP country ($($geoIp.countryCode)) mismatches target region ($($Target.Code))")
                Write-Host ('[MISMATCH] External IP country ({0}) differs from target region ({1})' -f $geoIp.countryCode, $Target.Code)
            }
            $winOffsetSec = [int]([System.TimeZoneInfo]::Local.GetUtcOffset((Get-Date)).TotalSeconds)
            if ($null -ne $geoIp.offset -and [int]$geoIp.offset -ne $winOffsetSec) {
                $leaks.Add("TimeZone UTC offset mismatch: Windows=$($winOffsetSec)s vs ExternalIP=$($geoIp.offset)s ($($geoIp.timezone))")
                Write-Host ('[LEAK] TimeZone UTC offset mismatch: Windows={0}s vs IP={1}s ({2}). Adjust --timezone to match exit IP city!' -f $winOffsetSec, $geoIp.offset, $geoIp.timezone)
            }
            if ($geoIp.proxy -or $geoIp.hosting) {
                Write-Host ('[WARN] External IP is flagged as Proxy={0}, Hosting/Datacenter={1} (may increase anti-fraud score).' -f $geoIp.proxy, $geoIp.hosting)
            }
        }
        if ($resp.Headers['Date']) {
            $serverUtc = [datetimeoffset]::Parse($resp.Headers['Date']).UtcDateTime
            $driftSec = [math]::Abs(([datetime]::UtcNow - $serverUtc).TotalSeconds)
            Write-Host ('[INFO] System clock drift vs HTTP Date: {0:N1}s' -f $driftSec)
            if ($driftSec -gt 5) {
                $leaks.Add("System UTC clock drift is $([math]::Round($driftSec, 1))s (>5s)")
                Write-Host ('[WARN] Clock drift is {0:N1}s (>5s); resync NTP.' -f $driftSec)
            }
        }
    } catch {
        Write-Host '[INFO] External GeoIP probe skipped (offline or timeout).'
    }

    if ($leaks.Count -eq 0) {
        Write-Host '[OK] No Russian markers detected in the audited account and machine settings.'
    } else {
        Write-Host ('[SUMMARY] Detected {0} regional/RU leak(s).' -f $leaks.Count)
    }
    if ($otherProfileCount -gt 0) {
        Write-Host ('[WARN] {0} existing user profile(s) still require their own regional configuration and audit.' -f $otherProfileCount)
    }
    return $leaks
}

function Save-RegionBackup {
    $backupDir = Join-Path $env:ProgramData 'srvx\region-backups'
    if (-not (Test-Path -LiteralPath $backupDir)) {
        New-Item -ItemType Directory -Path $backupDir -Force | Out-Null
    }
    $stamp = (Get-Date).ToString('yyyyMMdd-HHmmss')
    $backupPath = Join-Path $backupDir ('backup-' + $stamp + '.json')

    $nicSnap = @(Get-TargetNetAdapters | ForEach-Object {
        $idx = $_.InterfaceIndex
        [ordered]@{
            Name           = $_.Name
            InterfaceIndex = $idx
            InterfaceGuid  = $_.InterfaceGuid
            DnsV4          = @(Get-DnsClientServerAddress -InterfaceIndex $idx -AddressFamily IPv4 -ErrorAction SilentlyContinue | ForEach-Object { $_.ServerAddresses })
            DnsV6          = @(Get-DnsClientServerAddress -InterfaceIndex $idx -AddressFamily IPv6 -ErrorAction SilentlyContinue | ForEach-Object { $_.ServerAddresses })
        }
    })

    $snap = [ordered]@{
        Timestamp    = (Get-Date).ToString('o')
        ComputerName = $env:COMPUTERNAME
        Culture      = (Get-Culture).Name
        UICulture    = (Get-UICulture).Name
        UIOverride   = $(if (Get-WinUILanguageOverride -ErrorAction SilentlyContinue) { (Get-WinUILanguageOverride).Name } else { '' })
        GeoId        = (Get-WinHomeLocation).GeoId
        SystemLocale = (Get-WinSystemLocale).Name
        TimeZone     = (Get-TimeZone).Id
        Languages    = @(Get-WinUserLanguageList | ForEach-Object { @{ Tag = $_.LanguageTag; Tips = @($_.InputMethodTips) } })
        Adapters     = $nicSnap
    }
    $json = $snap | ConvertTo-Json -Depth 5
    [IO.File]::WriteAllText($backupPath, $json, (New-Object Text.UTF8Encoding $false))
    Write-Host ('[OK] Backup saved: ' + $backupPath)
}

function Export-InternationalUnattendXml {
    param(
        [string]$XmlPath,
        [string]$Culture,
        [int]$GeoId,
        [string]$SystemLocale,
        [string]$UILanguage,
        [string]$KeyboardTip
    )
    $xml = @"
<gs:GlobalizationServices xmlns:gs="urn:longhornGlobalizationUnattend">
  <gs:UserList>
    <gs:User UserID="Current" CopySettingsToDefaultUserAcct="true" CopySettingsToSystemAcct="true" />
  </gs:UserList>
  <gs:UserLocale>
    <gs:Locale Name="$Culture" SetAsCurrent="true" ResetAllSettings="true" />
  </gs:UserLocale>
  <gs:LocationPreferences>
    <gs:GeoID Value="$GeoId" />
  </gs:LocationPreferences>
  <gs:SystemLocale Name="$SystemLocale" />
  <gs:MUILanguagePreferences>
    <gs:MUILanguage Value="$UILanguage" />
  </gs:MUILanguagePreferences>
  <gs:InputPreferences>
    <gs:InputLanguageID Action="add" ID="$KeyboardTip" Default="true" />
  </gs:InputPreferences>
</gs:GlobalizationServices>
"@
    [IO.File]::WriteAllText($XmlPath, $xml, (New-Object Text.UTF8Encoding $false))
}

function Ensure-LanguagePack {
    param([string]$LanguageTag)
    $installed = Get-InstalledUiLanguages
    if (Test-LanguageInstalled -Tag $LanguageTag -Installed $installed) {
        Write-Host ("[OK] Language '{0}' is already installed." -f $LanguageTag)
        return $true
    }

    if (Get-Command Install-Language -ErrorAction SilentlyContinue) {
        Write-Host ("[INFO] Installing language pack '{0}' via Install-Language (may take several minutes)..." -f $LanguageTag)
        try {
            $null = Install-Language -Language $LanguageTag -CopyToSettings:$false -ErrorAction Stop
            $installedAfter = Get-InstalledUiLanguages
            if (Test-LanguageInstalled -Tag $LanguageTag -Installed $installedAfter) {
                return $true
            }
        } catch {
            Write-Warning ("Install-Language failed for '$LanguageTag': " + $_.Exception.Message)
        }
    }

    $installedFinal = Get-InstalledUiLanguages
    return (Test-LanguageInstalled -Tag $LanguageTag -Installed $installedFinal)
}

function Ensure-BasicTyping {
    param([string]$LanguageTag)
    if (Test-BasicTypingInstalled -Tag $LanguageTag) {
        Write-Host ("[OK] Basic typing for '{0}' is already installed." -f $LanguageTag)
        return $true
    }
    try {
        $caps = @(Get-WindowsCapability -Online -Name ("Language.Basic~~~{0}*" -f $LanguageTag) -ErrorAction Stop)
        foreach ($cap in $caps) {
            if ($cap.State -ne 'Installed') {
                Write-Host ('[INFO] Installing FOD capability ' + $cap.Name + '...')
                $res = Add-WindowsCapability -Online -Name $cap.Name -ErrorAction Stop
                if ($res.RestartNeeded) { $script:rebootRequired = $true }
            }
        }
    } catch {
        Write-Warning ("Basic typing install failed for '$LanguageTag': " + $_.Exception.Message)
    }
    return (Test-BasicTypingInstalled -Tag $LanguageTag)
}

# --- Entrypoint ---
if ($isCheckOnly) {
    $null = Get-AuditSummary -Target $cfg
    return
}

$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Administrator privileges are required. Connect with an elevated Administrator account.'
}

if ([string]::IsNullOrWhiteSpace([string]$cfg.Culture) -or [string]::IsNullOrWhiteSpace([string]$cfg.TimeZone)) {
    throw 'Invalid target profile: Culture and TimeZone are required.'
}

Write-Host ('Target Region: {0} ({1})' -f $cfg.Code, $cfg.Label)
$null = Get-AuditSummary -Target $cfg

Write-Section 'BACKUP'
Invoke-Step 'Save regional settings backup' { Save-RegionBackup }

Write-Section 'LANGUAGE & REGIONAL LOCALIZATION'
$effectiveUiLang = [string]$cfg.UILanguage
if (-not [bool]$cfg.SkipLanguageInstall) {
    $okUi = Ensure-LanguagePack -LanguageTag $effectiveUiLang
    if (-not $okUi) {
        $installedNow = Get-InstalledUiLanguages
        if (Test-LanguageInstalled -Tag 'en-US' -Installed $installedNow) {
            Write-Warning ("UI language '$effectiveUiLang' could not be installed; falling back UI language to installed 'en-US'.")
            $effectiveUiLang = 'en-US'
        } elseif ($effectiveUiLang -ne 'en-US') {
            $okEn = Ensure-LanguagePack -LanguageTag 'en-US'
            if ($okEn) { $effectiveUiLang = 'en-US' }
        }
    }
    if ($cfg.InputLanguage) {
        if (-not (Ensure-BasicTyping -LanguageTag ([string]$cfg.InputLanguage))) {
            $issues.Add("Basic typing for '$($cfg.InputLanguage)' is not installed.")
            Write-Warning ("Basic typing for '$($cfg.InputLanguage)' is not installed; keyboard setup may be incomplete.")
        }
    }
}

Invoke-Step 'Configure WinUserLanguageList and remove Russian layouts' {
    $list = New-WinUserLanguageList -Language ([string]$cfg.InputLanguage)
    $list[0].InputMethodTips.Clear()
    $list[0].InputMethodTips.Add([string]$cfg.KeyboardTip)
    if ([bool]$cfg.KeepEnUsFallback -and ([string]$cfg.InputLanguage -ine 'en-US')) {
        $enList = New-WinUserLanguageList -Language 'en-US'
        $enList[0].InputMethodTips.Clear()
        $enList[0].InputMethodTips.Add('0409:00000409')
        $list.Add($enList[0])
    }
    Set-WinUserLanguageList -LanguageList $list -Force -ErrorAction Stop

    # Clean HKCU Keyboard Layout Preload & Substitutes from Russian (0419)
    $preloadPath = 'HKCU:\Keyboard Layout\Preload'
    if (Test-Path -LiteralPath $preloadPath) {
        $props = Get-ItemProperty -LiteralPath $preloadPath
        foreach ($p in $props.PSObject.Properties) {
            if ($p.Name -match '^\d+$' -and ([string]$p.Value -match '0419$')) {
                Remove-ItemProperty -LiteralPath $preloadPath -Name $p.Name -ErrorAction SilentlyContinue
            }
        }
    }
    Set-RegValue -Path $preloadPath -Name '1' -Value ([string]$cfg.KeyboardKlid) -Type 'String'
    $subsPath = 'HKCU:\Keyboard Layout\Substitutes'
    if (Test-Path -LiteralPath $subsPath) {
        $props = Get-ItemProperty -LiteralPath $subsPath
        foreach ($p in $props.PSObject.Properties) {
            if ($p.Name -match '0419$' -or ([string]$p.Value -match '0419$')) {
                Remove-ItemProperty -LiteralPath $subsPath -Name $p.Name -ErrorAction SilentlyContinue
            }
        }
    }
    Set-RegValue -Path 'HKCU:\Control Panel\International\User Profile' -Name 'HttpAcceptLanguageOptOut' -Value 0 -Type 'DWord'
}

Invoke-Step 'Configure UI Language Override' {
    $installedNow = Get-InstalledUiLanguages
    if (Test-LanguageInstalled -Tag $effectiveUiLang -Installed $installedNow) {
        Set-WinUILanguageOverride -Language $effectiveUiLang -ErrorAction Stop
        if (Get-Command Set-SystemPreferredUILanguage -ErrorAction SilentlyContinue) {
            try { Set-SystemPreferredUILanguage -Language $effectiveUiLang -ErrorAction Stop } catch {}
        }
        $script:rebootRequired = $true
    } else {
        throw ("UI language '$effectiveUiLang' is not installed on this machine. Run without -SkipLanguageInstall or install the language pack.")
    }
}

Invoke-Step 'Configure Culture, Formats and GeoID' {
    Set-Culture -CultureInfo ([string]$cfg.Culture) -ErrorAction Stop
    Set-WinHomeLocation -GeoId ([int]$cfg.GeoId) -ErrorAction Stop

    $ci = [System.Globalization.CultureInfo]::GetCultureInfo([string]$cfg.Culture)
    $ri = New-Object System.Globalization.RegionInfo ([string]$cfg.Culture)
    $win3 = $ci.ThreeLetterWindowsLanguageName
    if ([string]::IsNullOrWhiteSpace($win3) -or $win3 -eq 'ZZZ') { $win3 = 'ENU' }
    $lcidHex = $ci.LCID.ToString('x8')
    $dial = if ($cfg.PSObject.Properties['DialCode'] -and $cfg.DialCode) { [string]$cfg.DialCode } else { '1' }

    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'Locale' -Value $lcidHex -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'LocaleName' -Value ([string]$cfg.Culture) -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'sLanguage' -Value $win3 -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'sCountry' -Value $ri.EnglishName -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'iCountry' -Value $dial -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'iMeasure' -Value $(if ($ri.IsMetric) { '0' } else { '1' }) -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International\Geo' -Name 'Nation' -Value ([string]$cfg.GeoId) -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International\Geo' -Name 'Name' -Value $ri.TwoLetterISORegionName -Type 'String'
}

Invoke-Step 'Configure System Locale (non-Unicode codepage)' {
    $currentSys = (Get-WinSystemLocale).Name
    if ($currentSys -ine [string]$cfg.SystemLocale) {
        Set-WinSystemLocale -SystemLocale ([string]$cfg.SystemLocale) -ErrorAction Stop
        $script:rebootRequired = $true
    }
}

Invoke-Step 'Propagate settings to Welcome screen and New Users' {
    Ensure-HkuDefaultMounted
    $copiedNative = $false
    if (Get-Command Copy-UserInternationalSettingsToSystem -ErrorAction SilentlyContinue) {
        Copy-UserInternationalSettingsToSystem -WelcomeScreen $true -NewUser $true -ErrorAction Stop
        $copiedNative = $true
    }
    if (-not $copiedNative) {
        $xmlPath = Join-Path $env:TEMP ('srvx-intl-' + [guid]::NewGuid().ToString('N') + '.xml')
        try {
            Export-InternationalUnattendXml -XmlPath $xmlPath -Culture ([string]$cfg.Culture) -GeoId ([int]$cfg.GeoId) -SystemLocale ([string]$cfg.SystemLocale) -UILanguage $effectiveUiLang -KeyboardTip ([string]$cfg.KeyboardTip)
            $proc = Start-Process -FilePath 'control.exe' -ArgumentList ('intl.cpl,,/f:"' + $xmlPath + '"') -Wait -PassThru -WindowStyle Hidden
            if ($proc.ExitCode -ne 0) { Write-Warning ('intl.cpl returned exit code ' + $proc.ExitCode) }
        } finally {
            if (Test-Path -LiteralPath $xmlPath) { Remove-Item -LiteralPath $xmlPath -Force -ErrorAction SilentlyContinue }
        }
    }

    # Explicitly clean HKU\.DEFAULT keyboard preload & Geo so Welcome screen never shows RU
    $defPreload = 'HKU:\.DEFAULT\Keyboard Layout\Preload'
    if (Test-Path -LiteralPath $defPreload) {
        $props = Get-ItemProperty -LiteralPath $defPreload
        foreach ($p in $props.PSObject.Properties) {
            if ($p.Name -match '^\d+$' -and ([string]$p.Value -match '0419$')) {
                Remove-ItemProperty -LiteralPath $defPreload -Name $p.Name -ErrorAction SilentlyContinue
            }
        }
    }
    # For non-Latin layouts with en-US fallback, keep US QWERTY as Preload 1 on Welcome screen so Latin passwords always type cleanly
    $defKlid = if ([bool]$cfg.KeepEnUsFallback) { '00000409' } else { [string]$cfg.KeyboardKlid }
    Set-RegValue -Path $defPreload -Name '1' -Value $defKlid -Type 'String'
    if ([bool]$cfg.KeepEnUsFallback -and ([string]$cfg.KeyboardKlid -ne '00000409')) {
        Set-RegValue -Path $defPreload -Name '2' -Value ([string]$cfg.KeyboardKlid) -Type 'String'
    }
    $ci = [System.Globalization.CultureInfo]::GetCultureInfo([string]$cfg.Culture)
    $ri = New-Object System.Globalization.RegionInfo ([string]$cfg.Culture)
    $win3 = $ci.ThreeLetterWindowsLanguageName
    if ([string]::IsNullOrWhiteSpace($win3) -or $win3 -eq 'ZZZ') { $win3 = 'ENU' }
    $lcidHex = $ci.LCID.ToString('x8')
    $dial = if ($cfg.PSObject.Properties['DialCode'] -and $cfg.DialCode) { [string]$cfg.DialCode } else { '1' }

    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'iCountry' -Value $dial -Type 'String'
    Set-RegValue -Path 'HKCU:\Control Panel\International' -Name 'sLanguage' -Value $win3 -Type 'String'
    Set-RegValue -Path 'HKU:\.DEFAULT\Control Panel\International' -Name 'Locale' -Value $lcidHex -Type 'String'
    Set-RegValue -Path 'HKU:\.DEFAULT\Control Panel\International' -Name 'LocaleName' -Value ([string]$cfg.Culture) -Type 'String'
    Set-RegValue -Path 'HKU:\.DEFAULT\Control Panel\International' -Name 'sLanguage' -Value $win3 -Type 'String'
    Set-RegValue -Path 'HKU:\.DEFAULT\Control Panel\International' -Name 'sCountry' -Value $ri.EnglishName -Type 'String'
    Set-RegValue -Path 'HKU:\.DEFAULT\Control Panel\International' -Name 'iCountry' -Value $dial -Type 'String'
    Set-RegValue -Path 'HKU:\.DEFAULT\Control Panel\International\Geo' -Name 'Nation' -Value ([string]$cfg.GeoId) -Type 'String'
    Set-RegValue -Path 'HKU:\.DEFAULT\Control Panel\International\Geo' -Name 'Name' -Value $ri.TwoLetterISORegionName -Type 'String'
}

if (-not [bool]$cfg.KeepRuLanguagePack) {
    Invoke-Step 'Remove ru-RU language pack and capabilities where possible' {
        $installedNow = Get-InstalledUiLanguages
        if (Test-LanguageInstalled -Tag 'ru-RU' -Installed $installedNow) {
            if (Get-Command Uninstall-Language -ErrorAction SilentlyContinue) {
                try {
                    Uninstall-Language -Language 'ru-RU' -ErrorAction Stop
                } catch {
                    Write-Warning ('Uninstall-Language ru-RU deferred (likely active base UI until reboot): ' + $_.Exception.Message)
                }
            }
        }
        $ruCaps = @(Get-WindowsCapability -Online -Name 'Language.*~~~ru-RU*' -ErrorAction SilentlyContinue | Where-Object { $_.State -eq 'Installed' })
        foreach ($cap in $ruCaps) {
            try {
                $res = Remove-WindowsCapability -Online -Name $cap.Name -ErrorAction Stop
                if ($res.RestartNeeded) { $script:rebootRequired = $true }
            } catch {
                Write-Warning ('Could not remove capability ' + $cap.Name + ': ' + $_.Exception.Message)
            }
        }
    }
}

Write-Section 'TIMEZONE & NTP'
Invoke-Step 'Set TimeZone and regional NTP servers' {
    Set-TimeZone -Id ([string]$cfg.TimeZone) -ErrorAction Stop
    $w32 = Get-Service -Name w32time -ErrorAction SilentlyContinue
    if ($w32) {
        Set-Service -Name w32time -StartupType Automatic -ErrorAction SilentlyContinue
        if ($w32.Status -ne 'Running') { Start-Service -Name w32time -ErrorAction SilentlyContinue }
        if ($cfg.NtpServers) {
            $out = & w32tm.exe /config ('/manualpeerlist:' + [string]$cfg.NtpServers) /syncfromflags:manual /reliable:no /update 2>&1
            if ($LASTEXITCODE -ne 0) { Write-Warning ('w32tm config warning: ' + ($out | Out-String).Trim()) }
        }
        $null = & w32tm.exe /resync /force 2>&1
    }
}

if (-not [bool]$cfg.SkipNetworkHygiene) {
    Write-Section 'NETWORK HYGIENE & ANTI-LEAK'
    Invoke-Step 'Configure neutral DNS and DNS-over-HTTPS on active adapters' {
        $adapters = Get-TargetNetAdapters
        if ($adapters.Count -eq 0) { throw 'No active non-Tailscale network adapters found.' }
        $dnsV4 = @($cfg.DnsV4 | ForEach-Object { [string]$_ } | Where-Object { $_ })
        $dnsV6 = @($cfg.DnsV6 | ForEach-Object { [string]$_ } | Where-Object { $_ })

        # Enable automatic DoH upgrade where Windows supports it
        Set-RegValue -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\Dnscache\Parameters' -Name 'EnableAutoDoh' -Value 2 -Type 'DWord'
        $dohSupported = [bool](Get-Command Add-DnsClientDohServerAddress -ErrorAction SilentlyContinue)
        $knownDoh = @{
            '1.1.1.1'         = 'https://cloudflare-dns.com/dns-query'
            '1.0.0.1'         = 'https://cloudflare-dns.com/dns-query'
            '9.9.9.9'         = 'https://dns.quad9.net/dns-query'
            '149.112.112.112' = 'https://dns.quad9.net/dns-query'
            '8.8.8.8'         = 'https://dns.google/dns-query'
            '8.8.4.4'         = 'https://dns.google/dns-query'
            '208.67.222.222'  = 'https://doh.opendns.com/dns-query'
            '208.67.220.220'  = 'https://doh.opendns.com/dns-query'
        }
        if ($dohSupported) {
            foreach ($serverIp in $dnsV4) {
                if ($knownDoh.ContainsKey($serverIp)) {
                    $existing = Get-DnsClientDohServerAddress -ServerAddress $serverIp -ErrorAction SilentlyContinue
                    if (-not $existing) {
                        Add-DnsClientDohServerAddress -ServerAddress $serverIp -DohTemplate $knownDoh[$serverIp] -AllowFallbackToUdp $true -AutoUpgrade $true -ErrorAction SilentlyContinue
                    }
                }
            }
        }

        foreach ($nic in $adapters) {
            Set-DnsClientServerAddress -InterfaceIndex $nic.InterfaceIndex -ServerAddresses $dnsV4 -ErrorAction Stop
            if ([bool]$cfg.DisableIPv6) {
                Disable-NetAdapterBinding -Name $nic.Name -ComponentID 'ms_tcpip6' -ErrorAction SilentlyContinue
            } elseif ($dnsV6.Count -gt 0) {
                $hasV6 = Get-NetAdapterBinding -Name $nic.Name -ComponentID 'ms_tcpip6' -ErrorAction SilentlyContinue
                if ($hasV6 -and $hasV6.Enabled) {
                    Set-DnsClientServerAddress -InterfaceIndex $nic.InterfaceIndex -ServerAddresses ($dnsV4 + $dnsV6) -ErrorAction SilentlyContinue
                }
            }
        }
        Clear-DnsClientCache
    }

    Invoke-Step 'Disable LLMNR, mDNS, NetBIOS over TCP/IP, WPAD, Teredo/ISATAP/6to4' {
        # LLMNR
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient' -Name 'EnableMulticast' -Value 0 -Type 'DWord'
        # mDNS
        Set-RegValue -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\Dnscache\Parameters' -Name 'EnableMDNS' -Value 0 -Type 'DWord'
        # NetBIOS over TCP/IP (on non-Tailscale adapters) + LMHOSTS
        Set-RegValue -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters' -Name 'EnableLMHOSTS' -Value 0 -Type 'DWord'
        $tailscaleGuids = @(Get-NetAdapter -IncludeHidden -ErrorAction SilentlyContinue | Where-Object { $_.InterfaceDescription -match 'Tailscale' } | ForEach-Object { $_.InterfaceGuid.ToLowerInvariant() })
        $netbtIfs = 'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces'
        if (Test-Path -LiteralPath $netbtIfs) {
            foreach ($ifKey in @(Get-ChildItem -LiteralPath $netbtIfs)) {
                $skip = $false
                foreach ($g in $tailscaleGuids) {
                    if ($ifKey.PSChildName.ToLowerInvariant() -like "*$g*") { $skip = $true; break }
                }
                if (-not $skip) {
                    Set-RegValue -Path $ifKey.PSPath -Name 'NetbiosOptions' -Value 2 -Type 'DWord'
                }
            }
        }
        # WPAD
        Set-RegValue -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' -Name 'AutoDetect' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Internet Settings\WinHttp' -Name 'DisableWpad' -Value 1 -Type 'DWord'
        # Teredo / ISATAP / 6to4
        $null = & netsh.exe interface teredo set state disabled 2>&1
        $null = & netsh.exe interface isatap set state disabled 2>&1
        $null = & netsh.exe interface 6to4 set state disabled 2>&1
    }
}

if (-not [bool]$cfg.SkipPrivacy) {
    Write-Section 'LOCATION, TELEMETRY & ANTI-TRACKING HARDENING'
    Invoke-Step 'Disable Windows Location Service, Sensors and Wi-Fi Hotspot reporting' {
        $null = Disable-ServiceSafe 'lfsvc'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\LocationAndSensors' -Name 'DisableLocation' -Value 1 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\LocationAndSensors' -Name 'DisableWindowsLocationProvider' -Value 1 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\LocationAndSensors' -Name 'DisableLocationScripting' -Value 1 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location' -Name 'Value' -Value 'Deny' -Type 'String'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location' -Name 'Value' -Value 'Deny' -Type 'String'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Microsoft\WcmSvc\wifinetworkmanager\config' -Name 'AutoConnectAllowedOEM' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Microsoft\PolicyManager\default\WiFi\AllowWiFiHotSpotReporting' -Name 'value' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Microsoft\PolicyManager\default\WiFi\AllowAutoConnectToWiFiSenseHotspots' -Name 'value' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\FindMyDevice' -Name 'AllowFindMyDevice' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Maps' -Name 'AutoDownloadAndUpdateMapData' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Maps' -Name 'AllowUntriggeredNetworkTrafficOnSettingsPage' -Value 0 -Type 'DWord'
    }

    Invoke-Step 'Disable Telemetry, Advertising ID, Input Personalization and Setting Sync' {
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' -Name 'AllowTelemetry' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' -Name 'MaxTelemetryAllowed' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' -Name 'DoNotShowFeedbackNotifications' -Value 1 -Type 'DWord'
        $null = Disable-ServiceSafe 'DiagTrack'
        $null = Disable-ServiceSafe 'dmwappushservice'

        Set-RegValue -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Privacy' -Name 'TailoredExperiencesWithDiagnosticDataEnabled' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\Siuf\Rules' -Name 'NumberOfSIUFInPeriod' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo' -Name 'Enabled' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\AdvertisingInfo' -Name 'DisabledByGroupPolicy' -Value 1 -Type 'DWord'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced' -Name 'Start_TrackProgs' -Value 0 -Type 'DWord'

        Set-RegValue -Path 'HKCU:\Software\Microsoft\InputPersonalization' -Name 'RestrictImplicitInkCollection' -Value 1 -Type 'DWord'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\InputPersonalization' -Name 'RestrictImplicitTextCollection' -Value 1 -Type 'DWord'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\InputPersonalization\TrainedDataStore' -Name 'HarvestContacts' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\Personalization\Settings' -Name 'AcceptedPrivacyPolicy' -Value 0 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\InputPersonalization' -Name 'AllowInputPersonalization' -Value 0 -Type 'DWord'

        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync' -Name 'DisableSettingSync' -Value 2 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync' -Name 'DisableSettingSyncUserOverride' -Value 1 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync' -Name 'DisableWindowsSettingSync' -Value 2 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync' -Name 'DisablePersonalizationSettingSync' -Value 2 -Type 'DWord'
        Set-RegValue -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync' -Name 'DisableAppSyncSettingSync' -Value 2 -Type 'DWord'
        Set-RegValue -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\SettingSync\Groups\Language' -Name 'Enabled' -Value 0 -Type 'DWord'
    }
}

if (-not [string]::IsNullOrWhiteSpace([string]$cfg.ComputerName)) {
    Write-Section 'COMPUTER NAME'
    $newName = ([string]$cfg.ComputerName).Trim()
    if ($newName -cne $env:COMPUTERNAME) {
        Invoke-Step ('Rename computer to ' + $newName) {
            Rename-Computer -NewName $newName -Force -ErrorAction Stop | Out-Null
            $script:rebootRequired = $true
        }
    } else {
        Write-Host ('[OK] ComputerName is already ' + $newName)
    }
}

$null = Get-AuditSummary -Target $cfg

Write-Section 'RESULT'
if ($issues.Count -gt 0) {
    Write-Host ('Completed with {0} issue(s):' -f $issues.Count)
    foreach ($issue in $issues) { Write-Host (' - ' + $issue) }
    throw 'Regional configuration finished with warnings/errors.'
}

if ($script:rebootRequired) {
    Write-Host '[INFO] Reboot is required for UI language, SystemLocale, or ComputerName changes to take full effect.'
}
if ([bool]$cfg.Reboot) {
    Write-Host '[INFO] Scheduling Windows reboot in 15 seconds...'
    Start-Process -FilePath 'shutdown.exe' -ArgumentList '/r /t 15 /c "srvx windows-region configuration applied"' -WindowStyle Hidden
}
Write-Host '[OK] Windows regional configuration completed.'
