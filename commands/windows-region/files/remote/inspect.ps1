#Requires -Version 5.0
param([Parameter(Mandatory = $true)][string]$ParamsBase64)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$request = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($ParamsBase64)) | ConvertFrom-Json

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
            if ($mapped -and $mapped.CountryCode) {
                if ($mapped.CountryCode -match '^[A-Z]{2}$') {
                    try {
                        $region = New-Object System.Globalization.RegionInfo $mapped.CountryCode
                        $mapped | Add-Member -NotePropertyName RegionName -NotePropertyValue $region.EnglishName
                        $mapped | Add-Member -NotePropertyName GeoId -NotePropertyValue $region.GeoId
                    } catch { }
                }
                Write-Output $mapped
            }
        } catch {
            continue
        }
    }
}

# Report capabilities and individual GeoIP observations. Go selects the profile.
$now = [datetime]::UtcNow
$info = [ordered]@{
    Observations = @(if ($request.Geo) { Get-RemoteGeoIpInfo })
    Cultures = @([Globalization.CultureInfo]::GetCultures([Globalization.CultureTypes]::SpecificCultures) |
        ForEach-Object { [pscustomobject]@{ Name = $_.Name; LCID = $_.LCID } })
    Zones = @([TimeZoneInfo]::GetSystemTimeZones() | ForEach-Object {
        [pscustomobject]@{
            ID = $_.Id
            Offset = [int]$_.GetUtcOffset($now).TotalSeconds
            BaseOffset = [int]$_.BaseUtcOffset.TotalSeconds
        }
    })
}
$json = $info | ConvertTo-Json -Depth 4 -Compress
[Console]::Out.WriteLine('SRVX_REGION_INFO=' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($json)))
