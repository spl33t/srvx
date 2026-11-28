#Requires -Version 5.0
<#
.SYNOPSIS
  Regional fingerprint presets, DNS providers, and validation helpers for srvx windows-region.
#>

Set-StrictMode -Version Latest

function Get-SrvxDnsPresets {
    return [ordered]@{
        Cloudflare = [pscustomobject]@{
            Name  = 'Cloudflare'
            DnsV4 = @('1.1.1.1', '1.0.0.1')
            DnsV6 = @('2606:4700:4700::1111', '2606:4700:4700::1001')
        }
        Quad9 = [pscustomobject]@{
            Name  = 'Quad9'
            DnsV4 = @('9.9.9.9', '149.112.112.112')
            DnsV6 = @('2620:fe::fe', '2620:fe::9')
        }
        Google = [pscustomobject]@{
            Name  = 'Google'
            DnsV4 = @('8.8.8.8', '8.8.4.4')
            DnsV6 = @('2001:4860:4860::8888', '2001:4860:4860::8844')
        }
        OpenDNS = [pscustomobject]@{
            Name  = 'OpenDNS'
            DnsV4 = @('208.67.222.222', '208.67.220.220')
            DnsV6 = @('2620:119:35::35', '2620:119:53::53')
        }
    }
}

function Get-SrvxRegionPresets {
    $dnsPresets = Get-SrvxDnsPresets
    $cf = $dnsPresets['Cloudflare']

    $list = @(
        [pscustomobject]@{
            Code             = 'US'
            Label            = 'United States (США)'
            Culture          = 'en-US'
            UILanguage       = 'en-US'
            SystemLocale     = 'en-US'
            GeoId            = 244
            DialCode         = '1'
            TimeZone         = 'Eastern Standard Time'
            InputLanguage    = 'en-US'
            KeyboardTip      = '0409:00000409'
            KeyboardKlid     = '00000409'
            KeepEnUsFallback = $false
            NtpServers       = '0.us.pool.ntp.org,0x8 1.us.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'GB'
            Label            = 'United Kingdom (Великобритания)'
            Culture          = 'en-GB'
            UILanguage       = 'en-GB'
            SystemLocale     = 'en-GB'
            GeoId            = 242
            DialCode         = '44'
            TimeZone         = 'GMT Standard Time'
            InputLanguage    = 'en-GB'
            KeyboardTip      = '0809:00000809'
            KeyboardKlid     = '00000809'
            KeepEnUsFallback = $false
            NtpServers       = '0.uk.pool.ntp.org,0x8 1.uk.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'DE'
            Label            = 'Germany (Германия)'
            Culture          = 'de-DE'
            UILanguage       = 'de-DE'
            SystemLocale     = 'de-DE'
            GeoId            = 94
            DialCode         = '49'
            TimeZone         = 'W. Europe Standard Time'
            InputLanguage    = 'de-DE'
            KeyboardTip      = '0407:00000407'
            KeyboardKlid     = '00000407'
            KeepEnUsFallback = $false
            NtpServers       = '0.de.pool.ntp.org,0x8 1.de.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'NL'
            Label            = 'Netherlands (Нидерланды)'
            Culture          = 'nl-NL'
            UILanguage       = 'nl-NL'
            SystemLocale     = 'nl-NL'
            GeoId            = 176
            DialCode         = '31'
            TimeZone         = 'W. Europe Standard Time'
            InputLanguage    = 'nl-NL'
            KeyboardTip      = '0413:00020409'
            KeyboardKlid     = '00020409'
            KeepEnUsFallback = $false
            NtpServers       = '0.nl.pool.ntp.org,0x8 1.nl.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'PL'
            Label            = 'Poland (Польша)'
            Culture          = 'pl-PL'
            UILanguage       = 'pl-PL'
            SystemLocale     = 'pl-PL'
            GeoId            = 191
            DialCode         = '48'
            TimeZone         = 'Central European Standard Time'
            InputLanguage    = 'pl-PL'
            KeyboardTip      = '0415:00000415'
            KeyboardKlid     = '00000415'
            KeepEnUsFallback = $false
            NtpServers       = '0.pl.pool.ntp.org,0x8 1.pl.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'FR'
            Label            = 'France (Франция)'
            Culture          = 'fr-FR'
            UILanguage       = 'fr-FR'
            SystemLocale     = 'fr-FR'
            GeoId            = 84
            DialCode         = '33'
            TimeZone         = 'Romance Standard Time'
            InputLanguage    = 'fr-FR'
            KeyboardTip      = '040c:0000040c'
            KeyboardKlid     = '0000040c'
            KeepEnUsFallback = $false
            NtpServers       = '0.fr.pool.ntp.org,0x8 1.fr.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'CA'
            Label            = 'Canada (Канада)'
            Culture          = 'en-CA'
            UILanguage       = 'en-CA'
            SystemLocale     = 'en-CA'
            GeoId            = 39
            DialCode         = '1'
            TimeZone         = 'Eastern Standard Time'
            InputLanguage    = 'en-CA'
            KeyboardTip      = '1009:00000409'
            KeyboardKlid     = '00000409'
            KeepEnUsFallback = $false
            NtpServers       = '0.ca.pool.ntp.org,0x8 1.ca.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'AU'
            Label            = 'Australia (Австралия)'
            Culture          = 'en-AU'
            UILanguage       = 'en-AU'
            SystemLocale     = 'en-AU'
            GeoId            = 12
            DialCode         = '61'
            TimeZone         = 'AUS Eastern Standard Time'
            InputLanguage    = 'en-AU'
            KeyboardTip      = '0c09:00000409'
            KeyboardKlid     = '00000409'
            KeepEnUsFallback = $false
            NtpServers       = '0.au.pool.ntp.org,0x8 1.au.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'ES'
            Label            = 'Spain (Испания)'
            Culture          = 'es-ES'
            UILanguage       = 'es-ES'
            SystemLocale     = 'es-ES'
            GeoId            = 217
            DialCode         = '34'
            TimeZone         = 'Romance Standard Time'
            InputLanguage    = 'es-ES'
            KeyboardTip      = '0c0a:0000040a'
            KeyboardKlid     = '0000040a'
            KeepEnUsFallback = $false
            NtpServers       = '0.es.pool.ntp.org,0x8 1.es.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'IT'
            Label            = 'Italy (Италия)'
            Culture          = 'it-IT'
            UILanguage       = 'it-IT'
            SystemLocale     = 'it-IT'
            GeoId            = 118
            DialCode         = '39'
            TimeZone         = 'W. Europe Standard Time'
            InputLanguage    = 'it-IT'
            KeyboardTip      = '0410:00000410'
            KeyboardKlid     = '00000410'
            KeepEnUsFallback = $false
            NtpServers       = '0.it.pool.ntp.org,0x8 1.it.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'TR'
            Label            = 'Turkiye (Турция)'
            Culture          = 'tr-TR'
            UILanguage       = 'tr-TR'
            SystemLocale     = 'tr-TR'
            GeoId            = 235
            DialCode         = '90'
            TimeZone         = 'Turkey Standard Time'
            InputLanguage    = 'tr-TR'
            KeyboardTip      = '041f:0000041f'
            KeyboardKlid     = '0000041f'
            KeepEnUsFallback = $false
            NtpServers       = '0.tr.pool.ntp.org,0x8 1.tr.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'AE'
            Label            = 'United Arab Emirates (ОАЭ)'
            Culture          = 'en-AE'
            UILanguage       = 'en-US'
            SystemLocale     = 'en-US'
            GeoId            = 224
            DialCode         = '971'
            TimeZone         = 'Arabian Standard Time'
            InputLanguage    = 'en-US'
            KeyboardTip      = '0409:00000409'
            KeyboardKlid     = '00000409'
            KeepEnUsFallback = $false
            NtpServers       = '0.pool.ntp.org,0x8 1.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'JP'
            Label            = 'Japan (Япония)'
            Culture          = 'ja-JP'
            UILanguage       = 'ja-JP'
            SystemLocale     = 'ja-JP'
            GeoId            = 122
            DialCode         = '81'
            TimeZone         = 'Tokyo Standard Time'
            InputLanguage    = 'ja-JP'
            KeyboardTip      = '0411:00000411'
            KeyboardKlid     = '00000411'
            KeepEnUsFallback = $true
            NtpServers       = '0.jp.pool.ntp.org,0x8 1.jp.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'SG'
            Label            = 'Singapore (Сингапур)'
            Culture          = 'en-SG'
            UILanguage       = 'en-GB'
            SystemLocale     = 'en-SG'
            GeoId            = 215
            DialCode         = '65'
            TimeZone         = 'Singapore Standard Time'
            InputLanguage    = 'en-SG'
            KeyboardTip      = '4809:00000409'
            KeyboardKlid     = '00000409'
            KeepEnUsFallback = $false
            NtpServers       = '0.sg.pool.ntp.org,0x8 1.sg.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'CH'
            Label            = 'Switzerland (Швейцария)'
            Culture          = 'de-CH'
            UILanguage       = 'de-DE'
            SystemLocale     = 'de-CH'
            GeoId            = 223
            DialCode         = '41'
            TimeZone         = 'W. Europe Standard Time'
            InputLanguage    = 'de-CH'
            KeyboardTip      = '0807:00000807'
            KeyboardKlid     = '00000807'
            KeepEnUsFallback = $false
            NtpServers       = '0.ch.pool.ntp.org,0x8 1.ch.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Quad9'
            DnsV4            = @($dnsPresets['Quad9'].DnsV4)
            DnsV6            = @($dnsPresets['Quad9'].DnsV6)
        }
        [pscustomobject]@{
            Code             = 'GE'
            Label            = 'Georgia (Грузия)'
            Culture          = 'ka-GE'
            UILanguage       = 'en-US'
            SystemLocale     = 'ka-GE'
            GeoId            = 88
            DialCode         = '995'
            TimeZone         = 'Georgian Standard Time'
            InputLanguage    = 'ka-GE'
            KeyboardTip      = '0437:00010437'
            KeyboardKlid     = '00010437'
            KeepEnUsFallback = $true
            NtpServers       = '0.ge.pool.ntp.org,0x8 1.ge.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'AM'
            Label            = 'Armenia (Армения)'
            Culture          = 'hy-AM'
            UILanguage       = 'en-US'
            SystemLocale     = 'hy-AM'
            GeoId            = 7
            DialCode         = '374'
            TimeZone         = 'Caucasus Standard Time'
            InputLanguage    = 'hy-AM'
            KeyboardTip      = '042b:0000042b'
            KeyboardKlid     = '0000042b'
            KeepEnUsFallback = $true
            NtpServers       = '0.am.pool.ntp.org,0x8 1.am.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'KZ'
            Label            = 'Kazakhstan (Казахстан)'
            Culture          = 'kk-KZ'
            UILanguage       = 'en-US'
            SystemLocale     = 'kk-KZ'
            GeoId            = 137
            DialCode         = '7'
            TimeZone         = 'Qyzylorda Standard Time'
            InputLanguage    = 'kk-KZ'
            KeyboardTip      = '043f:0000043f'
            KeyboardKlid     = '0000043f'
            KeepEnUsFallback = $true
            NtpServers       = '0.kz.pool.ntp.org,0x8 1.kz.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'RS'
            Label            = 'Serbia (Сербия)'
            Culture          = 'sr-Latn-RS'
            UILanguage       = 'en-US'
            SystemLocale     = 'sr-Latn-RS'
            GeoId            = 271
            DialCode         = '381'
            TimeZone         = 'Central Europe Standard Time'
            InputLanguage    = 'sr-Latn-RS'
            KeyboardTip      = '241a:0000081a'
            KeyboardKlid     = '0000081a'
            KeepEnUsFallback = $false
            NtpServers       = '0.rs.pool.ntp.org,0x8 1.rs.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'CY'
            Label            = 'Cyprus (Кипр)'
            Culture          = 'en-CY'
            UILanguage       = 'en-GB'
            SystemLocale     = 'en-GB'
            GeoId            = 59
            DialCode         = '357'
            TimeZone         = 'GTB Standard Time'
            InputLanguage    = 'en-GB'
            KeyboardTip      = '0809:00000809'
            KeyboardKlid     = '00000809'
            KeepEnUsFallback = $false
            NtpServers       = '0.cy.pool.ntp.org,0x8 1.cy.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'TH'
            Label            = 'Thailand (Таиланд)'
            Culture          = 'th-TH'
            UILanguage       = 'en-US'
            SystemLocale     = 'th-TH'
            GeoId            = 227
            DialCode         = '66'
            TimeZone         = 'SE Asia Standard Time'
            InputLanguage    = 'th-TH'
            KeyboardTip      = '041e:0000041e'
            KeyboardKlid     = '0000041e'
            KeepEnUsFallback = $true
            NtpServers       = '0.th.pool.ntp.org,0x8 1.th.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'VN'
            Label            = 'Vietnam (Вьетнам)'
            Culture          = 'vi-VN'
            UILanguage       = 'en-US'
            SystemLocale     = 'vi-VN'
            GeoId            = 251
            DialCode         = '84'
            TimeZone         = 'SE Asia Standard Time'
            InputLanguage    = 'vi-VN'
            KeyboardTip      = '042a:0000042a'
            KeyboardKlid     = '0000042a'
            KeepEnUsFallback = $true
            NtpServers       = '0.vn.pool.ntp.org,0x8 1.vn.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'IL'
            Label            = 'Israel (Израиль)'
            Culture          = 'he-IL'
            UILanguage       = 'en-US'
            SystemLocale     = 'he-IL'
            GeoId            = 117
            DialCode         = '972'
            TimeZone         = 'Israel Standard Time'
            InputLanguage    = 'he-IL'
            KeyboardTip      = '040d:0000040d'
            KeyboardKlid     = '0000040d'
            KeepEnUsFallback = $true
            NtpServers       = '0.il.pool.ntp.org,0x8 1.il.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'PT'
            Label            = 'Portugal (Португалия)'
            Culture          = 'pt-PT'
            UILanguage       = 'pt-PT'
            SystemLocale     = 'pt-PT'
            GeoId            = 193
            DialCode         = '351'
            TimeZone         = 'GMT Standard Time'
            InputLanguage    = 'pt-PT'
            KeyboardTip      = '0816:00000816'
            KeyboardKlid     = '00000816'
            KeepEnUsFallback = $false
            NtpServers       = '0.pt.pool.ntp.org,0x8 1.pt.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'AT'
            Label            = 'Austria (Австрия)'
            Culture          = 'de-AT'
            UILanguage       = 'de-DE'
            SystemLocale     = 'de-AT'
            GeoId            = 14
            DialCode         = '43'
            TimeZone         = 'W. Europe Standard Time'
            InputLanguage    = 'de-AT'
            KeyboardTip      = '0c07:00000407'
            KeyboardKlid     = '00000407'
            KeepEnUsFallback = $false
            NtpServers       = '0.at.pool.ntp.org,0x8 1.at.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'CZ'
            Label            = 'Czechia (Чехия)'
            Culture          = 'cs-CZ'
            UILanguage       = 'cs-CZ'
            SystemLocale     = 'cs-CZ'
            GeoId            = 75
            DialCode         = '420'
            TimeZone         = 'Central Europe Standard Time'
            InputLanguage    = 'cs-CZ'
            KeyboardTip      = '0405:00010405'
            KeyboardKlid     = '00010405'
            KeepEnUsFallback = $false
            NtpServers       = '0.cz.pool.ntp.org,0x8 1.cz.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'SE'
            Label            = 'Sweden (Швеция)'
            Culture          = 'sv-SE'
            UILanguage       = 'sv-SE'
            SystemLocale     = 'sv-SE'
            GeoId            = 221
            DialCode         = '46'
            TimeZone         = 'W. Europe Standard Time'
            InputLanguage    = 'sv-SE'
            KeyboardTip      = '041d:0000041d'
            KeyboardKlid     = '0000041d'
            KeepEnUsFallback = $false
            NtpServers       = '0.se.pool.ntp.org,0x8 1.se.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'BR'
            Label            = 'Brazil (Бразилия)'
            Culture          = 'pt-BR'
            UILanguage       = 'pt-BR'
            SystemLocale     = 'pt-BR'
            GeoId            = 32
            DialCode         = '55'
            TimeZone         = 'E. South America Standard Time'
            InputLanguage    = 'pt-BR'
            KeyboardTip      = '0416:00010416'
            KeyboardKlid     = '00010416'
            KeepEnUsFallback = $false
            NtpServers       = '0.br.pool.ntp.org,0x8 1.br.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
        [pscustomobject]@{
            Code             = 'MX'
            Label            = 'Mexico (Мексика)'
            Culture          = 'es-MX'
            UILanguage       = 'es-MX'
            SystemLocale     = 'es-MX'
            GeoId            = 166
            DialCode         = '52'
            TimeZone         = 'Central Standard Time (Mexico)'
            InputLanguage    = 'es-MX'
            KeyboardTip      = '080a:0000080a'
            KeyboardKlid     = '0000080a'
            KeepEnUsFallback = $false
            NtpServers       = '0.mx.pool.ntp.org,0x8 1.mx.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($cf.DnsV4)
            DnsV6            = @($cf.DnsV6)
        }
    )

    return $list
}

function Find-SrvxRegionPreset {
    param([string]$Code)
    if ([string]::IsNullOrWhiteSpace($Code)) { return $null }
    $normalized = $Code.Trim().ToUpperInvariant()
    foreach ($preset in (Get-SrvxRegionPresets)) {
        if ($preset.Code -eq $normalized) { return $preset }
    }
    return $null
}

function Test-SrvxCultureTag {
    param(
        [string]$Tag,
        [switch]$RequireFixedLcid
    )
    if ([string]::IsNullOrWhiteSpace($Tag)) { return $false }
    if ($Tag -notmatch '^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})+$') { return $false }
    try {
        $ci = [System.Globalization.CultureInfo]::GetCultureInfo($Tag)
        if ($null -eq $ci) { return $false }
        if ($RequireFixedLcid -and $ci.LCID -eq 4096) { return $false }
        $known = [System.Globalization.CultureInfo]::GetCultures([System.Globalization.CultureTypes]::SpecificCultures) |
            Where-Object { $_.Name -ieq $Tag } | Select-Object -First 1
        return ($null -ne $known)
    } catch {
        return $false
    }
}

function Test-SrvxIPv4Address {
    param([string]$Address)
    if ([string]::IsNullOrWhiteSpace($Address)) { return $false }
    $ip = $null
    if (-not [System.Net.IPAddress]::TryParse($Address.Trim(), [ref]$ip)) { return $false }
    return ($ip.AddressFamily -eq [System.Net.Sockets.AddressFamily]::InterNetwork)
}

function Test-SrvxTimeZoneId {
    param([string]$TimeZoneId)
    if ([string]::IsNullOrWhiteSpace($TimeZoneId)) { return $false }
    try {
        $null = [System.TimeZoneInfo]::FindSystemTimeZoneById($TimeZoneId.Trim())
        return $true
    } catch {
        return $false
    }
}

function Resolve-SrvxRegionProfile {
    param(
        [string]$RegionCode = '',
        [hashtable]$Overrides = @{}
    )

    $presets = Get-SrvxRegionPresets
    $base = $null
    if (-not [string]::IsNullOrWhiteSpace($RegionCode) -and $RegionCode.Trim().ToUpperInvariant() -ne 'CUSTOM') {
        $base = Find-SrvxRegionPreset -Code $RegionCode
        if ($null -eq $base) {
            $codes = ($presets | ForEach-Object { $_.Code }) -join ', '
            throw "Неизвестный код региона '$RegionCode'. Доступные пресеты: $codes, CUSTOM."
        }
    } else {
        $base = Find-SrvxRegionPreset -Code 'US'
        $base = [pscustomobject]@{
            Code             = 'CUSTOM'
            Label            = 'Custom Region'
            Culture          = $base.Culture
            UILanguage       = $base.UILanguage
            SystemLocale     = $base.SystemLocale
            GeoId            = $base.GeoId
            DialCode         = $base.DialCode
            TimeZone         = $base.TimeZone
            InputLanguage    = $base.InputLanguage
            KeyboardTip      = $base.KeyboardTip
            KeyboardKlid     = $base.KeyboardKlid
            KeepEnUsFallback = $false
            NtpServers       = '0.pool.ntp.org,0x8 1.pool.ntp.org,0x8 time.cloudflare.com,0x8'
            DnsProvider      = 'Cloudflare'
            DnsV4            = @($base.DnsV4)
            DnsV6            = @($base.DnsV6)
        }
    }

    $profile = [ordered]@{
        Code                = $base.Code
        Label               = $base.Label
        Culture             = $base.Culture
        UILanguage          = $base.UILanguage
        SystemLocale        = $base.SystemLocale
        GeoId               = [int]$base.GeoId
        DialCode            = $base.DialCode
        TimeZone            = $base.TimeZone
        InputLanguage       = $base.InputLanguage
        KeyboardTip         = $base.KeyboardTip
        KeyboardKlid        = $base.KeyboardKlid
        KeepEnUsFallback    = [bool]$base.KeepEnUsFallback
        NtpServers          = $base.NtpServers
        DnsProvider         = $base.DnsProvider
        DnsV4               = @($base.DnsV4)
        DnsV6               = @($base.DnsV6)
        ComputerName        = ''
        DisableIPv6         = $false
        SkipLanguageInstall = $false
        KeepRuLanguagePack  = $false
        SkipNetworkHygiene  = $false
        SkipPrivacy         = $false
        Reboot              = $false
        CheckOnly           = $false
    }

    foreach ($key in $Overrides.Keys) {
        $val = $Overrides[$key]
        if ($null -eq $val) { continue }
        switch ($key) {
            'Code'         { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.Code = ([string]$val).Trim().ToUpperInvariant() } }
            'Label'        { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.Label = ([string]$val).Trim() } }
            'Culture'      { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.Culture = ([string]$val).Trim() } }
            'UILanguage'   { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.UILanguage = ([string]$val).Trim() } }
            'SystemLocale' { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.SystemLocale = ([string]$val).Trim() } }
            'GeoId'        {
                $g = 0
                if (-not [int]::TryParse([string]$val, [ref]$g) -or $g -le 0) {
                    throw "GeoId должен быть положительным целым числом: '$val'."
                }
                $profile.GeoId = $g
            }
            'DialCode'     { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.DialCode = ([string]$val).Trim() } }
            'TimeZone'     { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.TimeZone = ([string]$val).Trim() } }
            'InputLanguage'{ if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.InputLanguage = ([string]$val).Trim() } }
            'KeyboardTip'  {
                $tip = ([string]$val).Trim()
                if ($tip) {
                    $profile.KeyboardTip = $tip
                    if ($tip -match '^[0-9a-fA-F]{4}:([0-9a-fA-F]{8})$') {
                        $profile.KeyboardKlid = $Matches[1].ToLowerInvariant()
                    }
                }
            }
            'KeyboardKlid' { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.KeyboardKlid = ([string]$val).Trim().ToLowerInvariant() } }
            'NtpServers'   { if (-not [string]::IsNullOrWhiteSpace([string]$val)) { $profile.NtpServers = ([string]$val).Trim() } }
            'DnsProvider'  {
                $pName = ([string]$val).Trim()
                if ($pName) {
                    $dnsPresets = Get-SrvxDnsPresets
                    $matched = $null
                    foreach ($k in $dnsPresets.Keys) {
                        if ($k -ieq $pName) { $matched = $dnsPresets[$k]; break }
                    }
                    if ($null -eq $matched) {
                        throw "Неизвестный DNS-провайдер '$pName'. Доступны: $($dnsPresets.Keys -join ', ')."
                    }
                    $profile.DnsProvider = $matched.Name
                    $profile.DnsV4 = @($matched.DnsV4)
                    $profile.DnsV6 = @($matched.DnsV6)
                }
            }
            'DnsV4' {
                $arr = @($val | ForEach-Object { ([string]$_).Trim() } | Where-Object { $_ })
                if ($arr.Count -gt 0) {
                    $profile.DnsProvider = 'Custom'
                    $profile.DnsV4 = $arr
                    $profile.DnsV6 = @()
                }
            }
            'ComputerName'        { $profile.ComputerName = ([string]$val).Trim() }
            'KeepEnUsFallback'    { $profile.KeepEnUsFallback = [bool]$val }
            'DisableIPv6'         { $profile.DisableIPv6 = [bool]$val }
            'SkipLanguageInstall' { $profile.SkipLanguageInstall = [bool]$val }
            'KeepRuLanguagePack'  { $profile.KeepRuLanguagePack = [bool]$val }
            'SkipNetworkHygiene'  { $profile.SkipNetworkHygiene = [bool]$val }
            'SkipPrivacy'         { $profile.SkipPrivacy = [bool]$val }
            'Reboot'              { $profile.Reboot = [bool]$val }
            'CheckOnly'           { $profile.CheckOnly = [bool]$val }
        }
    }

    if (-not (Test-SrvxCultureTag $profile.Culture)) {
        throw "Некорректная культура (Culture): '$($profile.Culture)'."
    }
    if (-not (Test-SrvxCultureTag $profile.UILanguage)) {
        throw "Некорректный язык интерфейса (UILanguage): '$($profile.UILanguage)'."
    }
    if (-not (Test-SrvxCultureTag $profile.SystemLocale -RequireFixedLcid)) {
        throw "Некорректная системная локаль (SystemLocale): '$($profile.SystemLocale)'."
    }
    if (-not (Test-SrvxCultureTag $profile.InputLanguage)) {
        throw "Некорректный язык ввода (InputLanguage): '$($profile.InputLanguage)'."
    }
    if ($profile.Culture -match '^ru(?:-|$)' -or $profile.UILanguage -match '^ru(?:-|$)' -or $profile.SystemLocale -match '^ru(?:-|$)') {
        throw 'Целевой профиль не должен содержать ru-* локали.'
    }
    if ($profile.KeyboardTip -notmatch '^[0-9a-fA-F]{4}:[0-9a-fA-F]{8}$') {
        throw "Некорректный KeyboardTip '$($profile.KeyboardTip)'. Ожидается формат LCID:KLID, например 0409:00000409."
    }
    if (-not (Test-SrvxTimeZoneId $profile.TimeZone)) {
        throw "Неизвестный часовой пояс Windows: '$($profile.TimeZone)'."
    }
    if ($profile.DnsV4.Count -eq 0) {
        throw 'Необходимо указать хотя бы один IPv4 DNS-сервер.'
    }
    foreach ($ip in $profile.DnsV4) {
        if (-not (Test-SrvxIPv4Address $ip)) {
            throw "Некорректный IPv4-адрес DNS: '$ip'."
        }
    }
    if (-not [string]::IsNullOrWhiteSpace($profile.ComputerName)) {
        if ($profile.ComputerName -notmatch '^[A-Za-z0-9][A-Za-z0-9-]{0,14}$' -or $profile.ComputerName.EndsWith('-')) {
            throw "Некорректное имя компьютера '$($profile.ComputerName)'. Допустимо до 15 ASCII-символов [A-Za-z0-9-], без '-' в начале/конце."
        }
    }

    return [pscustomobject]$profile
}

function ConvertFrom-IanaTimeZone {
    param(
        [string]$IanaTimeZone = '',
        [Nullable[int]]$OffsetSeconds = $null
    )

    $map = @{
        # Caucasus / Central Asia / Middle East
        'Asia/Tbilisi'        = 'Georgian Standard Time'
        'Asia/Yerevan'        = 'Caucasus Standard Time'
        'Asia/Baku'           = 'Azerbaijan Standard Time'
        'Asia/Almaty'         = 'Qyzylorda Standard Time'
        'Asia/Aqtau'          = 'Qyzylorda Standard Time'
        'Asia/Aqtobe'         = 'Qyzylorda Standard Time'
        'Asia/Atyrau'         = 'Qyzylorda Standard Time'
        'Asia/Oral'           = 'Qyzylorda Standard Time'
        'Asia/Qostanay'       = 'Qyzylorda Standard Time'
        'Asia/Qyzylorda'      = 'Qyzylorda Standard Time'
        'Asia/Tashkent'       = 'West Asia Standard Time'
        'Asia/Samarkand'      = 'West Asia Standard Time'
        'Asia/Bishkek'        = 'Central Asia Standard Time'
        'Asia/Dubai'          = 'Arabian Standard Time'
        'Asia/Muscat'         = 'Arabian Standard Time'
        'Asia/Jerusalem'      = 'Israel Standard Time'
        'Asia/Tel_Aviv'       = 'Israel Standard Time'
        'Europe/Istanbul'     = 'Turkey Standard Time'
        'Asia/Istanbul'       = 'Turkey Standard Time'
        # Europe
        'Europe/London'       = 'GMT Standard Time'
        'Europe/Dublin'       = 'GMT Standard Time'
        'Europe/Lisbon'       = 'GMT Standard Time'
        'Atlantic/Reykjavik'  = 'Greenwich Standard Time'
        'Europe/Berlin'       = 'W. Europe Standard Time'
        'Europe/Amsterdam'    = 'W. Europe Standard Time'
        'Europe/Zurich'       = 'W. Europe Standard Time'
        'Europe/Vienna'       = 'W. Europe Standard Time'
        'Europe/Rome'         = 'W. Europe Standard Time'
        'Europe/Stockholm'    = 'W. Europe Standard Time'
        'Europe/Oslo'         = 'W. Europe Standard Time'
        'Europe/Paris'        = 'Romance Standard Time'
        'Europe/Madrid'       = 'Romance Standard Time'
        'Europe/Brussels'     = 'Romance Standard Time'
        'Europe/Copenhagen'   = 'Romance Standard Time'
        'Europe/Warsaw'       = 'Central European Standard Time'
        'Europe/Zagreb'       = 'Central European Standard Time'
        'Europe/Belgrade'     = 'Central Europe Standard Time'
        'Europe/Prague'       = 'Central Europe Standard Time'
        'Europe/Budapest'     = 'Central Europe Standard Time'
        'Europe/Bratislava'   = 'Central Europe Standard Time'
        'Europe/Ljubljana'    = 'Central Europe Standard Time'
        'Europe/Podgorica'    = 'Central Europe Standard Time'
        'Europe/Athens'       = 'GTB Standard Time'
        'Europe/Bucharest'    = 'GTB Standard Time'
        'Europe/Sofia'        = 'FLE Standard Time'
        'Europe/Helsinki'     = 'FLE Standard Time'
        'Europe/Riga'         = 'FLE Standard Time'
        'Europe/Tallinn'      = 'FLE Standard Time'
        'Europe/Vilnius'      = 'FLE Standard Time'
        'Europe/Kyiv'         = 'FLE Standard Time'
        'Europe/Kiev'         = 'FLE Standard Time'
        'Europe/Chisinau'     = 'E. Europe Standard Time'
        'Asia/Nicosia'        = 'GTB Standard Time'
        'Europe/Nicosia'      = 'GTB Standard Time'
        # Americas
        'America/New_York'    = 'Eastern Standard Time'
        'America/Detroit'     = 'Eastern Standard Time'
        'America/Toronto'     = 'Eastern Standard Time'
        'America/Montreal'    = 'Eastern Standard Time'
        'America/Chicago'     = 'Central Standard Time'
        'America/Winnipeg'    = 'Central Standard Time'
        'America/Denver'      = 'Mountain Standard Time'
        'America/Phoenix'     = 'US Mountain Standard Time'
        'America/Edmonton'    = 'Mountain Standard Time'
        'America/Los_Angeles' = 'Pacific Standard Time'
        'America/Vancouver'   = 'Pacific Standard Time'
        'America/Anchorage'   = 'Alaskan Standard Time'
        'Pacific/Honolulu'    = 'Hawaiian Standard Time'
        'America/Halifax'     = 'Atlantic Standard Time'
        'America/Mexico_City' = 'Central Standard Time (Mexico)'
        'America/Sao_Paulo'   = 'E. South America Standard Time'
        'America/Argentina/Buenos_Aires' = 'Argentina Standard Time'
        # Asia-Pacific
        'Asia/Bangkok'        = 'SE Asia Standard Time'
        'Asia/Ho_Chi_Minh'    = 'SE Asia Standard Time'
        'Asia/Jakarta'        = 'SE Asia Standard Time'
        'Asia/Singapore'      = 'Singapore Standard Time'
        'Asia/Kuala_Lumpur'   = 'Singapore Standard Time'
        'Asia/Tokyo'          = 'Tokyo Standard Time'
        'Asia/Seoul'          = 'Korea Standard Time'
        'Asia/Hong_Kong'      = 'China Standard Time'
        'Asia/Shanghai'       = 'China Standard Time'
        'Asia/Taipei'         = 'Taipei Standard Time'
        'Asia/Kolkata'        = 'India Standard Time'
        'Australia/Sydney'    = 'AUS Eastern Standard Time'
        'Australia/Melbourne' = 'AUS Eastern Standard Time'
        'Australia/Brisbane'  = 'E. Australia Standard Time'
        'Australia/Adelaide'  = 'Cen. Australia Standard Time'
        'Australia/Perth'     = 'W. Australia Standard Time'
        'Pacific/Auckland'    = 'New Zealand Standard Time'
    }

    if (-not [string]::IsNullOrWhiteSpace($IanaTimeZone)) {
        $key = $IanaTimeZone.Trim()
        if ($map.ContainsKey($key) -and (Test-SrvxTimeZoneId $map[$key])) {
            return $map[$key]
        }
    }

    if ($null -ne $OffsetSeconds) {
        $targetSpan = [TimeSpan]::FromSeconds([double]$OffsetSeconds)
        $allTz = [System.TimeZoneInfo]::GetSystemTimeZones()
        $nonRu = @($allTz | Where-Object {
            $_.Id -notmatch 'Russian|Ekaterinburg|Kaliningrad|Samara|Omsk|Novosibirsk|Krasnoyarsk|Irkutsk|Yakutsk|Vladivostok|Magadan|Kamchatka|Sakhalin|Saratov|Astrakhan|Volgograd|Tomsk'
        })
        foreach ($tz in $nonRu) {
            if ($tz.GetUtcOffset([datetime]::UtcNow) -eq $targetSpan) {
                return $tz.Id
            }
        }
        foreach ($tz in $nonRu) {
            if ($tz.BaseUtcOffset -eq $targetSpan) {
                return $tz.Id
            }
        }
    }

    return ''
}

function Resolve-SrvxRegionProfileFromGeo {
    param(
        [Parameter(Mandatory = $true)]$GeoInfo,
        [hashtable]$Overrides = @{}
    )

    $cc = ([string]$GeoInfo.CountryCode).Trim().ToUpperInvariant()
    if ([string]::IsNullOrWhiteSpace($cc) -or $cc -notmatch '^[A-Z]{2}$') {
        throw "Не удалось определить двухбуквенный код страны по GeoIP ('$cc')."
    }
    if ($cc -eq 'RU') {
        throw "Внешний IP удалённого ПК определяется как RU ($($GeoInfo.Query)). Включите VPN или Tailscale Exit Node в нужном регионе перед --auto, либо выберите регион вручную."
    }

    $ianaTz = if ($GeoInfo.PSObject.Properties['TimeZone']) { [string]$GeoInfo.TimeZone } else { '' }
    $offsetSec = if ($GeoInfo.PSObject.Properties['OffsetSeconds'] -and $null -ne $GeoInfo.OffsetSeconds) { [int]$GeoInfo.OffsetSeconds } else { $null }
    $winTz = ConvertFrom-IanaTimeZone -IanaTimeZone $ianaTz -OffsetSeconds $offsetSec

    $merged = @{}
    foreach ($k in $Overrides.Keys) { $merged[$k] = $Overrides[$k] }

    $preset = Find-SrvxRegionPreset -Code $cc
    if ($null -ne $preset) {
        if (-not $merged.ContainsKey('TimeZone') -and $winTz) {
            $merged['TimeZone'] = $winTz
        }
        return Resolve-SrvxRegionProfile -RegionCode $cc -Overrides $merged
    }

    # Dynamic build for any country outside the built-in presets
    $ri = New-Object System.Globalization.RegionInfo $cc
    $specific = [System.Globalization.CultureInfo]::GetCultures([System.Globalization.CultureTypes]::SpecificCultures) |
        Where-Object { $_.Name -like "*-$cc" -and $_.Name -notmatch '^ru(?:-|$)' }
    $enCulture = $specific | Where-Object { $_.Name -like "en-$cc" } | Select-Object -First 1
    $primaryCulture = if ($enCulture) { $enCulture } else { $specific | Select-Object -First 1 }
    $cultureTag = if ($primaryCulture) { $primaryCulture.Name } else { 'en-US' }
    $sysLocale = if ($primaryCulture -and $primaryCulture.LCID -ne 4096) { $primaryCulture.Name } else { 'en-US' }
    $uiLang = if ($cultureTag -match '^en-') { 'en-US' } else { 'en-US' }

    if (-not $winTz) { $winTz = 'UTC' }

    $dynOverrides = @{
        Code          = $cc
        Label         = "$($ri.EnglishName) (GeoIP)"
        Culture       = $cultureTag
        UILanguage    = $uiLang
        SystemLocale  = $sysLocale
        GeoId         = $ri.GeoId
        TimeZone      = $winTz
        InputLanguage = 'en-US'
        KeyboardTip   = '0409:00000409'
        NtpServers    = "0.$($cc.ToLowerInvariant()).pool.ntp.org,0x8 1.$($cc.ToLowerInvariant()).pool.ntp.org,0x8 time.cloudflare.com,0x8"
    }
    foreach ($k in $merged.Keys) { $dynOverrides[$k] = $merged[$k] }

    return Resolve-SrvxRegionProfile -RegionCode 'CUSTOM' -Overrides $dynOverrides
}
