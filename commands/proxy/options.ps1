#Requires -Version 5.0
# Pure CLI/configuration helpers, shared with offline tests.
function Read-ProxyOptions([string[]]$Arguments) {
    $result = @{ Action = 'run'; Target = ''; Url = ''; Domain = ''; Port = 0; Tls = 'auto'; Json = $false; DryRun = $false; Help = $false }
    $seen = @{}
    for ($i = 0; $i -lt $Arguments.Count; $i++) {
        $arg = $Arguments[$i]
        if ($arg -in @('--help', '-h', '/?')) { $result.Help = $true; return $result }
        if ($i -eq 0 -and $arg -eq 'setup') { $result.Action = 'setup'; continue }
        if ($seen.ContainsKey($arg)) { throw "Duplicate option: $arg" }
        $seen[$arg] = $true
        switch ($arg) {
            '--json' { $result.Json = $true }
            '--dry-run' { $result.DryRun = $true }
            { $_ -in @('--target', '--url', '--domain', '--port', '--tls') } {
                if ($i + 1 -ge $Arguments.Count -or $Arguments[$i + 1].StartsWith('--')) { throw "Value required for $arg" }
                $value = $Arguments[++$i]
                switch ($arg) {
                    '--target' { $result.Target = $value }
                    '--url' { $result.Url = $value }
                    '--domain' { $result.Domain = $value }
                    '--port' { $result.Port = ConvertTo-ProxyPort $value }
                    '--tls' {
                        if ($value -notin @('auto', 'public', 'internal')) { throw '--tls must be auto, public or internal.' }
                        $result.Tls = $value
                    }
                }
            }
            default { throw "Unknown option: $arg. Use srvx proxy --help." }
        }
    }
    if ($result.Url -and ($result.Domain -or $result.Port)) { throw 'Use --url or --domain/--port together.' }
    if ($result.Action -eq 'setup' -and ($result.Target -or $result.Url -or $result.Domain -or $result.Port -or $result.Tls -ne 'auto')) {
        throw 'setup installs the proxy service. Pass target/URL/TLS options to srvx proxy afterward.'
    }
    return $result
}

function ConvertTo-ProxyPort([string]$Value) {
    $number = 0
    if (-not [int]::TryParse($Value, [ref]$number) -or $number -lt 1 -or $number -gt 65535) { throw "Invalid TCP port: $Value" }
    return $number
}

function ConvertTo-ProxyUri([string]$Value, [switch]$Public) {
    $uri = $null
    if ($Value -match '[\s\\"{}]' -or -not [Uri]::TryCreate($Value, [UriKind]::Absolute, [ref]$uri) -or
        $uri.Scheme -notin @('http', 'https') -or -not $uri.Host -or $uri.UserInfo -or
        $uri.AbsolutePath -ne '/' -or $uri.Query -or $uri.Fragment) {
        throw "Expected an HTTP(S) origin without credentials, path, query or fragment: $Value"
    }
    if ($Public -and $uri.Scheme -ne 'https') { throw 'The public URL must use https://.' }
    $null = ConvertTo-ProxyPort ([string]$uri.Port)
    return $uri
}

function Test-ProxyPrivateHost([string]$Name) {
    $ip = $null
    if ([Net.IPAddress]::TryParse($Name.Trim('[', ']'), [ref]$ip)) {
        $bytes = $ip.GetAddressBytes()
        if ($ip.IsIPv4MappedToIPv6) { return Test-ProxyPrivateHost $ip.MapToIPv4().ToString() }
        if ($bytes.Length -eq 4) {
            return ($bytes[0] -in @(0, 10, 127) -or $bytes[0] -ge 224 -or
                ($bytes[0] -eq 100 -and $bytes[1] -ge 64 -and $bytes[1] -le 127) -or
                ($bytes[0] -eq 169 -and $bytes[1] -eq 254) -or
                ($bytes[0] -eq 172 -and $bytes[1] -ge 16 -and $bytes[1] -le 31) -or
                ($bytes[0] -eq 192 -and $bytes[1] -eq 168))
        }
        return ([Net.IPAddress]::IsLoopback($ip) -or $ip.Equals([Net.IPAddress]::IPv6Any) -or
            ($bytes[0] -band 254) -eq 252 -or $ip.IsIPv6LinkLocal -or $ip.IsIPv6Multicast -or $ip.IsIPv6SiteLocal)
    }
    return ($Name -notmatch '\.' -or $Name -match '(?i)\.(localhost|local|internal|test|invalid)$')
}

function Get-ProxyHost([Uri]$Uri) {
    $name = $Uri.DnsSafeHost.ToLowerInvariant()
    $ip = $null
    if ([Net.IPAddress]::TryParse($name, [ref]$ip)) { return $ip.ToString().ToLowerInvariant() }
    return $name
}

function Get-ProxyAuthority([Uri]$Uri) {
    $name = Get-ProxyHost $Uri
    if ($name.Contains(':')) { $name = '[' + $name + ']' }
    if (-not $Uri.IsDefaultPort) { $name += ':' + $Uri.Port }
    return $name
}

function New-ProxyRoute([hashtable]$Options, [string]$Server, [int]$TunnelPort) {
    if (-not $Options.Target) { throw '--target is required, for example --target http://localhost:5173.' }
    $target = ConvertTo-ProxyUri $Options.Target
    if ($target.HostNameType -notin @([UriHostNameType]::Dns, [UriHostNameType]::IPv4, [UriHostNameType]::IPv6)) { throw 'Invalid target host.' }
    if ($target.Host -match '%') { throw 'IPv6 scope identifiers are not supported.' }
    $hostName = if ($Options.Domain) { $Options.Domain } else { $Server }
    if ($Options.Url) {
        $public = ConvertTo-ProxyUri $Options.Url -Public
    } else {
        if ($hostName -match '[:/]' -and $hostName -notmatch '^\[?[0-9a-fA-F:]+\]?$') { throw 'Use --url for a complete public URL.' }
        if ($hostName.Contains(':') -and -not $hostName.StartsWith('[')) { $hostName = '[' + $hostName + ']' }
        $port = if ($Options.Port) { $Options.Port } elseif ($Options.Domain) { 443 } else { 8443 }
        $public = ConvertTo-ProxyUri ("https://${hostName}:$port") -Public
    }
    $publicHost = Get-ProxyHost $public
    $publicUrl = 'https://' + (Get-ProxyAuthority $public)
    if ($publicHost -match '%' -or $publicHost -notmatch '^[a-z0-9.:-]+$') { throw 'Use an ASCII/punycode hostname or an IP without a scope identifier.' }
    if ($public.Port -in @(80, 20191, 20192)) { throw 'Public port 80, 20191 or 20192 is reserved by the proxy service.' }
    $private = Test-ProxyPrivateHost $publicHost
    $tls = if ($Options.Tls -eq 'auto') { if ($private) { 'internal' } else { 'public' } } else { $Options.Tls }
    if ($tls -eq 'public' -and $private) { throw 'A public CA cannot issue a certificate for this private/local address. Use --tls internal.' }
    $ip = $null
    $isIp = [Net.IPAddress]::TryParse($publicHost, [ref]$ip)
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $id = ([BitConverter]::ToString($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($publicUrl)))).Replace('-', '').Substring(0, 24).ToLowerInvariant() }
    finally { $sha.Dispose() }
    return [ordered]@{
        id = $id; lease = [guid]::NewGuid().ToString('N'); url = $publicUrl
        host = $publicHost; port = $public.Port; tls = $tls; ip = $isIp
        target = $target.Scheme + '://' + (Get-ProxyAuthority $target); targetHost = (Get-ProxyHost $target)
        targetPort = $target.Port; targetScheme = $target.Scheme; targetAuthority = (Get-ProxyAuthority $target)
        tunnelPort = $TunnelPort
    }
}

function Get-ProxyConnectionInfo($Route) {
    return [ordered]@{
        url = $Route.url; target = $Route.target; tls = $Route.tls
        hmr = [ordered]@{ protocol = 'wss'; host = $Route.host; clientPort = $Route.port }
    }
}
