#Requires -Version 5.0
<#
.SYNOPSIS
  Local orchestrator for srvx windows-region: parses CLI arguments or runs an
  interactive wizard, validates the regional profile, and executes
  remote/configure.ps1 on the target Windows machine via SSH or WinRM.
#>
param(
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$CliArgs = @()
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$cmdDir = $PSScriptRoot
$srvxRoot = if ($env:SRVX_ROOT) { $env:SRVX_ROOT } else { Split-Path -Parent (Split-Path -Parent $cmdDir) }
. (Join-Path $cmdDir 'profiles.ps1')

$script:cachedSshPassword = ''
$script:cachedWinRmCred = $null

function Show-Usage {
    $presets = Get-SrvxRegionPresets
    Write-Host ''
    Write-Host 'Использование: srvx windows-region [РЕГИОН] [параметры]'
    Write-Host 'Алиасы:        srvx region | srvx set-region'
    Write-Host ''
    Write-Host 'Режимы:'
    Write-Host '  (без аргументов)          Интерактивный мастер выбора региона и параметров'
    Write-Host '  --auto                   Определить регион и часовой пояс по внешнему GeoIP удалённого ПК'
    Write-Host '  --check                  Только аудит текущего отпечатка и утечек региона'
    Write-Host '  --region <КОД>           Выбрать пресет (или указать КОД первым аргументом)'
    Write-Host '  --help, -h               Показать эту справку'
    Write-Host ''
    Write-Host 'Параметры настройки и переопределения:'
    Write-Host '  --culture <tag>          Культура/форматы (например, en-US, de-DE, ka-GE)'
    Write-Host '  --ui-lang <tag>          Язык интерфейса Windows (Display Language)'
    Write-Host '  --system-locale <tag>    Локаль программ без Юникода (System Locale)'
    Write-Host '  --geoid <число>          Windows GeoID (например, 244 = US, 88 = GE, 94 = DE)'
    Write-Host '  --timezone <id>          Часовой пояс Windows (например, "Georgian Standard Time")'
    Write-Host '  --keyboard <LCID:KLID>   Раскладка клавиатуры (например, 0409:00000409)'
    Write-Host '  --input-lang <tag>       Язык ввода в WinUserLanguageList'
    Write-Host '  --dns <провайдер|IP,...> Cloudflare, Quad9, Google, OpenDNS или список IPv4'
    Write-Host '  --ntp <серверы>          NTP-серверы через пробел'
    Write-Host '  --hostname <имя>         Переименовать компьютер (до 15 ASCII символов)'
    Write-Host '  --keep-en-us             Добавить en-US клавиатуру вторым языком'
    Write-Host '  --disable-ipv6           Отключить IPv6 на физических адаптерах'
    Write-Host '  --skip-lang              Не устанавливать язык интерфейса и компонент ввода'
    Write-Host '  --keep-ru-pack           Не удалять языковой пакет ru-RU'
    Write-Host '  --skip-network           Не менять DNS и сетевые параметры'
    Write-Host '  --skip-privacy           Не менять настройки геолокации и телеметрии'
    Write-Host '  --physical               ПК физически в регионе (включает --skip-network и --skip-privacy)'
    Write-Host '  --reboot                 Перезагрузить удалённый Windows после настройки'
    Write-Host '  --yes, -y                Без подтверждения перед применением'
    Write-Host ''
    Write-Host 'Доступные пресеты:'
    foreach ($p in $presets) {
        Write-Host ('  {0,-6} {1,-32} {2,-10} Geo={3,-4} TZ={4}' -f $p.Code, $p.Label, $p.Culture, $p.GeoId, $p.TimeZone)
    }
    Write-Host ''
    Write-Host 'Примеры:'
    Write-Host '  srvx region --check'
    Write-Host '  srvx region --auto'
    Write-Host '  srvx region --auto --disable-ipv6 --yes --reboot'
    Write-Host '  srvx region GE --yes'
    Write-Host '  srvx region DE --dns Quad9 --disable-ipv6 --hostname WS-DE-01'
    Write-Host ''
}

function Parse-CliOptions {
    param([string[]]$ArgsList)

    $result = @{
        Help       = $false
        HasAction  = $false
        AutoGeo    = $false
        RegionCode = ''
        Yes        = $false
        Overrides  = @{}
    }

    for ($i = 0; $i -lt $ArgsList.Count; $i++) {
        $raw = [string]$ArgsList[$i]
        if ([string]::IsNullOrWhiteSpace($raw)) { continue }
        $key = $raw.Trim()
        $norm = $key.TrimStart('-').ToLowerInvariant()

        if ($key -eq '/?' -or $norm -in @('h', 'help')) {
            $result.Help = $true
            return $result
        }

        switch ($norm) {
            'auto'                { $result.AutoGeo = $true; $result.HasAction = $true; continue }
            'auto-geo'            { $result.AutoGeo = $true; $result.HasAction = $true; continue }
            'geo'                 { $result.AutoGeo = $true; $result.HasAction = $true; continue }
            'check'               { $result.Overrides['CheckOnly'] = $true; $result.HasAction = $true; continue }
            'checkonly'           { $result.Overrides['CheckOnly'] = $true; $result.HasAction = $true; continue }
            'yes'                 { $result.Yes = $true; continue }
            'y'                   { $result.Yes = $true; continue }
            'keep-en-us'          { $result.Overrides['KeepEnUsFallback'] = $true; continue }
            'keepenus'            { $result.Overrides['KeepEnUsFallback'] = $true; continue }
            'disable-ipv6'        { $result.Overrides['DisableIPv6'] = $true; continue }
            'disableipv6'         { $result.Overrides['DisableIPv6'] = $true; continue }
            'skip-lang'           { $result.Overrides['SkipLanguageInstall'] = $true; continue }
            'skiplang'            { $result.Overrides['SkipLanguageInstall'] = $true; continue }
            'skip-language-install' { $result.Overrides['SkipLanguageInstall'] = $true; continue }
            'keep-ru-pack'        { $result.Overrides['KeepRuLanguagePack'] = $true; continue }
            'skip-network'        { $result.Overrides['SkipNetworkHygiene'] = $true; continue }
            'skip-privacy'        { $result.Overrides['SkipPrivacy'] = $true; continue }
            'physical'            { $result.Overrides['SkipNetworkHygiene'] = $true; $result.Overrides['SkipPrivacy'] = $true; continue }
            'in-region'           { $result.Overrides['SkipNetworkHygiene'] = $true; $result.Overrides['SkipPrivacy'] = $true; continue }
            'reboot'              { $result.Overrides['Reboot'] = $true; continue }
            default {
                if ($key.StartsWith('-')) {
                    if ($i + 1 -ge $ArgsList.Count) { throw "Параметр '$key' требует значение." }
                    $val = [string]$ArgsList[++$i]
                    switch ($norm) {
                        'region'        { $result.RegionCode = $val; $result.HasAction = $true }
                        'culture'       { $result.Overrides['Culture'] = $val }
                        'ui-lang'       { $result.Overrides['UILanguage'] = $val }
                        'ui'            { $result.Overrides['UILanguage'] = $val }
                        'uilanguage'    { $result.Overrides['UILanguage'] = $val }
                        'system-locale' { $result.Overrides['SystemLocale'] = $val }
                        'systemlocale'  { $result.Overrides['SystemLocale'] = $val }
                        'geoid'         { $result.Overrides['GeoId'] = $val }
                        'timezone'      { $result.Overrides['TimeZone'] = $val }
                        'tz'            { $result.Overrides['TimeZone'] = $val }
                        'keyboard'      { $result.Overrides['KeyboardTip'] = $val }
                        'input-lang'    { $result.Overrides['InputLanguage'] = $val }
                        'ntp'           { $result.Overrides['NtpServers'] = $val }
                        'hostname'      { $result.Overrides['ComputerName'] = $val }
                        'computer-name' { $result.Overrides['ComputerName'] = $val }
                        'computername'  { $result.Overrides['ComputerName'] = $val }
                        'dns' {
                            $dnsPresets = Get-SrvxDnsPresets
                            $isPreset = $false
                            foreach ($k in $dnsPresets.Keys) {
                                if ($k -ieq $val) { $isPreset = $true; break }
                            }
                            if ($isPreset) {
                                $result.Overrides['DnsProvider'] = $val
                            } else {
                                $ips = New-Object System.Collections.Generic.List[string]
                                foreach ($part in @($val -split '[,;\s]+' | Where-Object { $_ })) { $ips.Add($part) }
                                while ($i + 1 -lt $ArgsList.Count -and (Test-SrvxIPv4Address ([string]$ArgsList[$i + 1]))) {
                                    $ips.Add(([string]$ArgsList[++$i]).Trim())
                                }
                                $result.Overrides['DnsV4'] = $ips.ToArray()
                            }
                        }
                        default { throw "Неизвестный параметр: $key. Используйте --help." }
                    }
                } elseif (-not $result.RegionCode) {
                    $result.RegionCode = $key
                    $result.HasAction = $true
                } else {
                    throw "Лишний позиционный аргумент: $key. Используйте --help."
                }
            }
        }
    }

    return $result
}

. (Join-Path $srvxRoot 'shared\ssh\windows_transport.ps1')

function Invoke-RemoteViaWinRm {
    param(
        [Parameter(Mandatory = $true)][string]$Server,
        [Parameter(Mandatory = $true)][string]$ScriptPath,
        [Parameter(Mandatory = $true)][string]$ParamsBase64,
        [switch]$CaptureOutput
    )

    $endpoint = $null
    foreach ($candidate in @(@{ Port = 5986; SSL = $true }, @{ Port = 5985; SSL = $false })) {
        if (-not (Test-TcpPortLocal $Server $candidate.Port)) { continue }
        try {
            $null = Test-WSMan -ComputerName $Server -Port $candidate.Port -UseSSL:$candidate.SSL -ErrorAction Stop
            $endpoint = $candidate
            break
        } catch {
            $endpoint = $candidate
        }
    }
    if ($null -eq $endpoint) { return @{ Status = 'Unavailable'; ExitCode = 2; Output = @() } }

    $cred = $script:cachedWinRmCred
    if ($null -eq $cred) {
        Write-Host ("WinRM доступен на {0}:{1}. Требуются права администратора." -f $Server, $endpoint.Port)
        $cred = Get-Credential -Message ("Administrator account on $Server")
        if ($null -eq $cred) { return @{ Status = 'AuthFailed'; ExitCode = 1; Output = @() } }
        $script:cachedWinRmCred = $cred
    }

    try {
        if ($CaptureOutput) {
            $out = @(Invoke-Command -ComputerName $Server -Port $endpoint.Port -UseSSL:$endpoint.SSL -Credential $cred -FilePath $ScriptPath -ArgumentList $ParamsBase64 -ErrorAction Stop)
            return @{ Status = 'Success'; ExitCode = 0; Output = $out }
        }
        Invoke-Command -ComputerName $Server -Port $endpoint.Port -UseSSL:$endpoint.SSL -Credential $cred -FilePath $ScriptPath -ArgumentList $ParamsBase64 -ErrorAction Stop
        return @{ Status = 'Success'; ExitCode = 0; Output = @() }
    } catch {
        $script:cachedWinRmCred = $null
        Write-Host ('[ОШИБКА] WinRM: ' + $_.Exception.Message)
        return @{ Status = 'RemoteFailed'; ExitCode = 1; Output = @() }
    }
}

function Build-RemoteGeoProbeCommand {
    # Compact pure-ASCII script sent directly via -EncodedCommand (zero stdin wait)
    $probe = @'
$ErrorActionPreference = 'Stop'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12 } catch {}
function Get-Json([string]$u) {
    $r = [Net.HttpWebRequest]::Create($u); $r.Timeout = 4000; $r.ReadWriteTimeout = 4000; $r.UserAgent = 'curl/8.0'
    $resp = $r.GetResponse()
    try { $sr = New-Object IO.StreamReader($resp.GetResponseStream(), [Text.Encoding]::UTF8); return ($sr.ReadToEnd() | ConvertFrom-Json) } finally { $resp.Close() }
}
$res = New-Object Collections.Generic.List[object]
try { $d = Get-Json 'https://ipwho.is/'; if ($d -and $d.success) { $res.Add([pscustomobject]@{ Source='ipwho.is'; Query=[string]$d.ip; CountryCode=([string]$d.country_code).ToUpperInvariant(); Country=[string]$d.country; Region=[string]$d.region; City=[string]$d.city; TimeZone=[string]$d.timezone.id; OffsetSeconds=[int]$d.timezone.offset; Isp=[string]$d.connection.isp }) } } catch {}
try { $d = Get-Json 'http://ip-api.com/json/?fields=status,countryCode,country,city,regionName,timezone,offset,isp,query'; if ($d -and $d.status -eq 'success') { $res.Add([pscustomobject]@{ Source='ip-api'; Query=[string]$d.query; CountryCode=([string]$d.countryCode).ToUpperInvariant(); Country=[string]$d.country; Region=[string]$d.regionName; City=[string]$d.city; TimeZone=[string]$d.timezone; OffsetSeconds=[int]$d.offset; Isp=[string]$d.isp }) } } catch {}
try { $d = Get-Json 'https://ipapi.co/json/'; if ($d -and $d.country_code) { $o=0; if($d.utc_offset -match '^([+-])(\d{2})(\d{2})$'){ $s=if($Matches[1] -eq '-'){-1}else{1}; $o=$s*(([int]$Matches[2]*3600)+([int]$Matches[3]*60)) }; $res.Add([pscustomobject]@{ Source='ipapi.co'; Query=[string]$d.ip; CountryCode=([string]$d.country_code).ToUpperInvariant(); Country=[string]$d.country_name; Region=[string]$d.region; City=[string]$d.city; TimeZone=[string]$d.timezone; OffsetSeconds=$o; Isp=[string]$d.org }) } } catch {}
if ($res.Count -eq 0) { throw 'All GeoIP providers failed.' }
$w = ($res | Group-Object CountryCode | Sort-Object Count -Descending | Select-Object -First 1).Name
$c = $res | Where-Object { $_.CountryCode -eq $w } | Select-Object -First 1
$c | Add-Member -NotePropertyName Sources -NotePropertyValue (($res | ForEach-Object { '{0}:{1}({2})' -f $_.Source,$_.CountryCode,$_.Query }) -join '; ') -Force
$b = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes(($c | ConvertTo-Json -Compress)))
Write-Output 'SRVX_GEO_B64_START'; for ($i=0; $i -lt $b.Length; $i+=60) { Write-Output $b.Substring($i, [Math]::Min(60, $b.Length-$i)) }; Write-Output 'SRVX_GEO_B64_END'
'@
    $enc = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($probe))
    return ('powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand ' + $enc)
}

function Invoke-RemoteConfigure {
    param(
        [Parameter(Mandatory = $true)]$PayloadObj,
        [switch]$CaptureOutput
    )

    $remoteScriptPath = Join-Path $cmdDir 'remote\configure.ps1'
    if (-not (Test-Path -LiteralPath $remoteScriptPath)) {
        throw "Не найден удалённый скрипт: $remoteScriptPath"
    }

    $isGeoProbe = ($PayloadObj.PSObject.Properties['ProbeGeoOnly'] -and [bool]$PayloadObj.ProbeGeoOnly)
    $paramsJson = $PayloadObj | ConvertTo-Json -Depth 5 -Compress
    $paramsB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($paramsJson))

    $port = 22
    if ($env:PORT -and [int]::TryParse($env:PORT, [ref]$port)) { } else { $port = 22 }

    if ($env:USER -and (Test-TcpPortLocal $env:SERVER $port)) {
        $sshArgs = @{
            Server       = $env:SERVER
            Port         = $port
            User         = $env:USER
            SshKey       = $env:SSH_KEY
            PasswordFile = $env:PASSWORD_FILE
        }
        if ($isGeoProbe) {
            $sshResult = Invoke-RemoteViaSsh @sshArgs -RemoteCommand (Build-RemoteGeoProbeCommand) -CaptureOutput:$CaptureOutput
        } else {
            $sshResult = Invoke-RemoteScriptFileViaSsh @sshArgs -ScriptPath $remoteScriptPath `
                -RemoteArguments @('-ParamsBase64', $paramsB64) -RemotePrefix 'srvx-region' -CaptureOutput:$CaptureOutput
        }

        if ($sshResult.Status -eq 'Success') { return $sshResult }
        if ($sshResult.Status -eq 'RemoteFailed') { return $sshResult }
    } elseif (-not $env:USER) {
        Write-Host '[INFO] USER не задан в config.bat — пробуем WinRM...'
    } else {
        Write-Host "[INFO] SSH порт $port недоступен — пробуем WinRM..."
    }

    $winrmResult = Invoke-RemoteViaWinRm `
        -Server $env:SERVER `
        -ScriptPath $remoteScriptPath `
        -ParamsBase64 $paramsB64 `
        -CaptureOutput:$CaptureOutput
    if ($winrmResult.Status -in @('Success', 'RemoteFailed')) { return $winrmResult }

    Write-Host ''
    Write-Host '[ОШИБКА] Не удалось подключиться ни по SSH, ни по WinRM.'
    Write-Host 'Убедитесь, что выполнена первоначальная настройка доступа (через RDP):'
    Write-Host '  srvx setup-windows-access'
    return @{ Status = 'Unavailable'; ExitCode = 1; Output = @() }
}

function ConvertFrom-RemoteGeoOutput {
    param([object[]]$Lines)
    $cleanText = ($Lines | ForEach-Object { ([string]$_) -replace '\x1b\[[0-9;?]*[A-Za-z]', '' }) -join "`n"
    if ($cleanText -match 'SRVX_GEO_B64_START([\s\S]*?)SRVX_GEO_B64_END') {
        $b64 = ($Matches[1] -replace '\s', '')
        if ($b64) {
            $json = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($b64))
            return ($json | ConvertFrom-Json)
        }
    }
    foreach ($line in @($cleanText -split "`r?`n")) {
        if ($line -match 'SRVX_GEO_JSON=(\{.*\})') {
            return ($Matches[1] | ConvertFrom-Json)
        }
    }
    return $null
}

function Get-RemoteGeoInfo {
    Write-Host 'Определяем внешнее GeoIP удалённого компьютера...'
    $res = Invoke-RemoteConfigure -PayloadObj ([pscustomobject]@{ ProbeGeoOnly = $true }) -CaptureOutput
    if ($res.Status -ne 'Success') {
        if ($res.Output -and $res.Output.Count -gt 0) {
            $res.Output | ForEach-Object { Write-Host ('  [remote] ' + $_) }
        }
        throw "Не удалось определить GeoIP на удалённом компьютере (код $($res.ExitCode))."
    }
    $geo = ConvertFrom-RemoteGeoOutput -Lines $res.Output
    if ($null -eq $geo) {
        Write-Host '[DEBUG] Ответ удалённого компьютера:'
        if ($res.Output -and $res.Output.Count -gt 0) {
            $res.Output | ForEach-Object { Write-Host ('  [remote] ' + $_) }
        } else {
            Write-Host '  [remote] <пусто>'
        }
        throw 'Удалённый компьютер не вернул данные SRVX_GEO_JSON.'
    }
    Write-Host ('[GEO] IP: {0} | Страна: {1} ({2}) | Город: {3} | Часовой пояс: {4} | ISP: {5}' -f $geo.Query, $geo.Country, $geo.CountryCode, $geo.City, $geo.TimeZone, $geo.Isp)
    if ($geo.PSObject.Properties['Sources'] -and $geo.Sources) {
        Write-Host ('[GEO] Источники: {0}' -f $geo.Sources)
    }
    return $geo
}

function Read-PromptTrim([string]$Prompt) {
    $ans = Read-Host $Prompt
    if ($null -eq $ans) { return '' }
    return ([string]$ans).Trim()
}

function Read-WizardCommonOverrides {
    param(
        [hashtable]$Overrides,
        $PresetProfile = $null
    )

    Write-Host ''
    Write-Host 'Находится ли компьютер физически в выбранном регионе?'
    Write-Host '  y - Да: настроить только ОС, язык, локаль и время (не трогать сеть/DNS и службы)'
    Write-Host '  N - Нет: полная настройка отпечатка (ОС + сеть/DNS + отключение геолокации/телеметрии)'
    $physAns = Read-PromptTrim 'Физически в выбранном регионе? [y/N]'
    $isPhysical = ($physAns -match '^(y|yes|д|да)$')
    if ($isPhysical) {
        $Overrides['SkipNetworkHygiene'] = $true
        $Overrides['SkipPrivacy'] = $true
    }

    if ($null -ne $PresetProfile -and $PresetProfile.Culture -and $PresetProfile.UILanguage -and ($PresetProfile.Culture -ine $PresetProfile.UILanguage)) {
        Write-Host ''
        Write-Host ("Для региона {0}: культура={1}, рекомендуемый UI={2}" -f $PresetProfile.Code, $PresetProfile.Culture, $PresetProfile.UILanguage)
        $uiChoice = Read-PromptTrim ("Язык интерфейса Windows [Enter = $($PresetProfile.UILanguage), 2 = $($PresetProfile.Culture)]")
        if ($uiChoice -eq '2') {
            $Overrides['UILanguage'] = $PresetProfile.Culture
        }
    }

    if (-not $isPhysical) {
        Write-Host ''
        $dnsInput = Read-PromptTrim 'DNS провайдер (Cloudflare / Quad9 / Google / OpenDNS) или IP через запятую [Enter = Cloudflare]'
        if ($dnsInput) {
            $dnsPresets = Get-SrvxDnsPresets
            $isPreset = $false
            foreach ($k in $dnsPresets.Keys) {
                if ($k -ieq $dnsInput) { $isPreset = $true; break }
            }
            if ($isPreset) {
                $Overrides['DnsProvider'] = $dnsInput
            } else {
                $Overrides['DnsV4'] = @($dnsInput -split '[,;\s]+' | Where-Object { $_ })
            }
        }

        $ipv6Ans = Read-PromptTrim 'Отключить IPv6 на физических адаптерах? Это может нарушить работу сети; обычно оставляйте N [y/N]'
        if ($ipv6Ans -match '^(y|yes|д|да)$') { $Overrides['DisableIPv6'] = $true }
    } else {
        Write-Host ''
    }

    $hostInput = Read-PromptTrim 'Новое имя компьютера (ASCII до 15 символов, Enter = не менять)'
    if ($hostInput) { $Overrides['ComputerName'] = $hostInput }

    $langAns = Read-PromptTrim 'Установить язык интерфейса и компонент ввода при необходимости? [Y/n]'
    if ($langAns -match '^(n|no|н|нет)$') { $Overrides['SkipLanguageInstall'] = $true }

    $rebAns = Read-PromptTrim 'Перезагрузить удалённый компьютер после применения настроек? [y/N]'
    if ($rebAns -match '^(y|yes|д|да)$') { $Overrides['Reboot'] = $true }
}

function Invoke-InteractiveWizard {
    $presets = Get-SrvxRegionPresets
    Write-Host ''
    Write-Host '=========================================='
    Write-Host ' srvx — смена региона и настройка отпечатка'
    Write-Host '=========================================='
    Write-Host ('Сервер: {0}' -f $env:SERVER)
    Write-Host ''
    Write-Host 'Выберите целевой регион:'
    Write-Host '  [ G] Определить автоматически по текущему GeoIP удалённого ПК (--auto)'
    for ($i = 0; $i -lt $presets.Count; $i++) {
        $p = $presets[$i]
        Write-Host ('  [{0,2}] {1,-4} {2,-32} ({3}, Geo={4}, {5})' -f ($i + 1), $p.Code, $p.Label, $p.Culture, $p.GeoId, $p.TimeZone)
    }
    $customIdx = $presets.Count + 1
    Write-Host ('  [{0,2}] CUSTOM (ввести все параметры вручную)' -f $customIdx)
    Write-Host '  [ A] Только аудит текущего отпечатка (--check)'
    Write-Host '  [ 0] Выход'
    Write-Host ''

    $choice = Read-PromptTrim 'Выбор'
    if (-not $choice -or $choice -eq '0') { return $null }
    if ($choice -match '^(a|audit|check)$') {
        return [pscustomobject]@{
            Code      = ''
            Label     = 'Audit'
            CheckOnly = $true
        }
    }

    if ($choice -match '^(g|geo|auto)$') {
        $geo = Get-RemoteGeoInfo
        $confirmGeo = Read-PromptTrim ("Определён регион $($geo.CountryCode) ($($geo.Country), $($geo.City)). Enter = использовать $($geo.CountryCode), либо введите другой код страны (например GE)")
        if ($confirmGeo) {
            $manualCode = $confirmGeo.ToUpperInvariant()
            $baseProfile = Resolve-SrvxRegionProfile -RegionCode $manualCode
            $overrides = @{}
            Read-WizardCommonOverrides -Overrides $overrides -PresetProfile $baseProfile
            return Resolve-SrvxRegionProfile -RegionCode $manualCode -Overrides $overrides
        }
        $geoProfile = Resolve-SrvxRegionProfileFromGeo -GeoInfo $geo
        $overrides = @{}
        Read-WizardCommonOverrides -Overrides $overrides -PresetProfile $geoProfile
        return Resolve-SrvxRegionProfileFromGeo -GeoInfo $geo -Overrides $overrides
    }

    $regionCode = ''
    $num = 0
    if ([int]::TryParse($choice, [ref]$num)) {
        if ($num -ge 1 -and $num -le $presets.Count) {
            $regionCode = $presets[$num - 1].Code
        } elseif ($num -eq $customIdx) {
            $regionCode = 'CUSTOM'
        } else {
            throw "Нет такого пункта: $choice"
        }
    } else {
        $regionCode = $choice.ToUpperInvariant()
    }

    $overrides = @{}
    if ($regionCode -eq 'CUSTOM') {
        Write-Host ''
        Write-Host '--- Ручная настройка параметров (Enter = значение US по умолчанию) ---'
        $v = Read-PromptTrim 'Culture (например en-US, de-DE, ka-GE) [en-US]'; if ($v) { $overrides['Culture'] = $v }
        $v = Read-PromptTrim 'UI Display Language [как Culture или en-US]'; if ($v) { $overrides['UILanguage'] = $v }
        $v = Read-PromptTrim 'System Locale non-Unicode [en-US]'; if ($v) { $overrides['SystemLocale'] = $v }
        $v = Read-PromptTrim 'GeoID число (например 244=US, 88=GE, 94=DE) [244]'; if ($v) { $overrides['GeoId'] = $v }
        $v = Read-PromptTrim 'Windows TimeZone ID [Eastern Standard Time]'; if ($v) { $overrides['TimeZone'] = $v }
        $v = Read-PromptTrim 'Input Language [en-US]'; if ($v) { $overrides['InputLanguage'] = $v }
        $v = Read-PromptTrim 'Keyboard TIP LCID:KLID [0409:00000409]'; if ($v) { $overrides['KeyboardTip'] = $v }
        $v = Read-PromptTrim 'NTP серверы [0.pool.ntp.org,0x8 time.cloudflare.com,0x8]'; if ($v) { $overrides['NtpServers'] = $v }
        Read-WizardCommonOverrides -Overrides $overrides
    } else {
        $baseProfile = Resolve-SrvxRegionProfile -RegionCode $regionCode
        Read-WizardCommonOverrides -Overrides $overrides -PresetProfile $baseProfile
    }

    return Resolve-SrvxRegionProfile -RegionCode $regionCode -Overrides $overrides
}

# --- Main ---
try {
    $parsed = Parse-CliOptions -ArgsList $CliArgs
    if ($parsed.Help) {
        Show-Usage
        exit 0
    }

    if (-not $env:SERVER) {
        throw 'SERVER не задан. Запустите команду из папки проекта с config.bat.'
    }
    if ($env:SERVER_OS -ine 'windows') {
        throw 'Команда windows-region предназначена только для серверов с SERVER_OS=windows.'
    }

    $profile = $null
    $skipConfirm = [bool]$parsed.Yes

    if (-not $parsed.HasAction -and $parsed.Overrides.Count -eq 0) {
        $profile = Invoke-InteractiveWizard
        if ($null -eq $profile) { exit 0 }
    } elseif ($parsed.AutoGeo) {
        $geo = Get-RemoteGeoInfo
        $profile = Resolve-SrvxRegionProfileFromGeo -GeoInfo $geo -Overrides $parsed.Overrides
    } elseif ([bool]($parsed.Overrides['CheckOnly']) -and -not $parsed.RegionCode) {
        $profile = [pscustomobject]@{
            Code      = ''
            Label     = 'Audit'
            CheckOnly = $true
        }
    } else {
        $profile = Resolve-SrvxRegionProfile -RegionCode $parsed.RegionCode -Overrides $parsed.Overrides
    }

    $isCheckOnly = [bool]($profile.PSObject.Properties['CheckOnly'] -and $profile.CheckOnly)

    if (-not $isCheckOnly) {
        Write-Host ''
        Write-Host '--- План конфигурации Windows ---'
        Write-Host ('  Сервер:         {0}' -f $env:SERVER)
        Write-Host ('  Регион:         {0} ({1})' -f $profile.Code, $profile.Label)
        Write-Host ('  Culture:        {0}' -f $profile.Culture)
        Write-Host ('  UI Language:    {0}' -f $profile.UILanguage)
        Write-Host ('  System Locale:  {0}' -f $profile.SystemLocale)
        Write-Host ('  GeoID:          {0}' -f $profile.GeoId)
        Write-Host ('  TimeZone:       {0}' -f $profile.TimeZone)
        Write-Host ('  Keyboard TIP:   {0} (Keep en-US={1})' -f $profile.KeyboardTip, $profile.KeepEnUsFallback)
        if ($profile.SkipNetworkHygiene) {
            Write-Host '  Сеть / DNS:     не менять (сохраняются настройки провайдера/системы)'
        } else {
            Write-Host ('  DNS:            {0} ({1})' -f $profile.DnsProvider, ($profile.DnsV4 -join ', '))
            Write-Host ('  Disable IPv6:   {0}' -f $profile.DisableIPv6)
        }
        Write-Host ('  Приватность/Гео: {0}' -f $(if ($profile.SkipPrivacy) { 'не менять (службы/геолокация сохраняются)' } else { 'отключение lfsvc, телеметрии, AdID, SettingSync' }))
        Write-Host ('  ComputerName:   {0}' -f $(if ($profile.ComputerName) { $profile.ComputerName } else { '(не менять)' }))
        Write-Host ('  Skip Lang Pack: {0}' -f $profile.SkipLanguageInstall)
        Write-Host ('  Reboot After:   {0}' -f $profile.Reboot)
        Write-Host ''

        if (-not $skipConfirm) {
            $confirm = Read-PromptTrim 'Применить эти настройки на удалённом Windows? [y/N]'
            if ($confirm -notmatch '^(y|yes|д|да)$') {
                Write-Host 'Отменено.'
                exit 0
            }
        }
    }

    $execRes = Invoke-RemoteConfigure -PayloadObj $profile
    exit $execRes.ExitCode
} catch {
    Write-Host ('[ОШИБКА] ' + $_.Exception.Message)
    exit 1
}
