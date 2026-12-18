param(
    [Parameter(Mandatory = $true)][string]$ProjectDir,
    [Parameter(Mandatory = $true)][string]$Server,
    [ValidateSet('Prepare', 'Wait')][string]$Action = 'Prepare',
    [switch]$KeyValue,
    [int]$TimeoutSeconds = 1800
)
$ErrorActionPreference = 'Stop'
$marker = Join-Path $ProjectDir '.srvx-ssh-setup'

if ($Action -eq 'Wait') {
    if (-not (Test-Path -LiteralPath $marker)) { return }
    $initial = [IO.File]::ReadAllLines($marker)
    if ($initial.Length -ne 2 -or $initial[0] -ne $Server -or $initial[1] -notmatch '^[a-fA-F0-9]{32}$') { return }
    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    while ([DateTime]::UtcNow -lt $deadline) {
        if (-not (Test-Path -LiteralPath $marker)) { return }
        $current = [IO.File]::ReadAllLines($marker)
        if ($current.Length -ne 2 -or $current[1] -ne $initial[1]) { return }
        try {
            & (Join-Path $PSScriptRoot 'import_ssh_user_from_taildrop.ps1') -ProjectDir $ProjectDir -Server $Server | Out-Null
        } catch { return }
        if (-not (Test-Path -LiteralPath $marker)) { return }
        Start-Sleep -Seconds 2
    }
    return
}

$target = ''
$reportId = ''
if ($env:TAILSCALE -eq '1') {
    $tailscale = Join-Path $env:ProgramFiles 'Tailscale\tailscale.exe'
    if (-not (Test-Path -LiteralPath $tailscale)) {
        $command = Get-Command tailscale.exe -ErrorAction SilentlyContinue
        if ($command) { $tailscale = $command.Source }
    }
    if (Test-Path -LiteralPath $tailscale) {
        $candidate = (& $tailscale ip -4 | Select-Object -First 1)
        if ($LASTEXITCODE -eq 0 -and $candidate -and $candidate.Trim() -match '^100(?:\.\d{1,3}){3}$') {
            $target = $candidate.Trim()
            $reportId = [guid]::NewGuid().ToString('N')
            [IO.File]::WriteAllText($marker, ($Server + "`n" + $reportId + "`n"), [Text.Encoding]::ASCII)
            $arguments = '-NoProfile -ExecutionPolicy Bypass -File "' + $PSCommandPath + '" -Action Wait -ProjectDir "' + $ProjectDir + '" -Server "' + $Server + '"'
            Start-Process -FilePath powershell.exe -ArgumentList $arguments -WindowStyle Hidden | Out-Null
        }
    }
}

if ($KeyValue) {
    Write-Output ('TARGET=' + $target)
    Write-Output ('ID=' + $reportId)
} else {
    [pscustomobject]@{ Target = $target; Id = $reportId }
}
