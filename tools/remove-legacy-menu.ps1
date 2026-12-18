# Removes only the Explorer menu entries created by the archived bat client.
[CmdletBinding(SupportsShouldProcess = $true, ConfirmImpact = 'Low')]
param(
    [string]$LegacyRoot
)

$ErrorActionPreference = 'Stop'
if ([string]::IsNullOrWhiteSpace($LegacyRoot)) {
    $LegacyRoot = Split-Path -Parent $PSScriptRoot
}
$legacyBat = Join-Path ([IO.Path]::GetFullPath($LegacyRoot)) 'srvx.bat'
$menus = @(
    'Registry::HKEY_CURRENT_USER\Software\Classes\Directory\Background\shell\srvx',
    'Registry::HKEY_CURRENT_USER\Software\Classes\Directory\shell\srvx'
)

foreach ($menu in $menus) {
    Write-Output "[*] Checking legacy Explorer entry: $menu"
    if (-not (Test-Path -LiteralPath $menu)) {
        Write-Output '[OK] Entry is already absent.'
        continue
    }
    $entry = Get-Item -LiteralPath $menu
    $commandPath = $menu + '\command'
    if (-not (Test-Path -LiteralPath $commandPath)) {
        throw "Unexpected menu structure; no changes made: $menu"
    }
    $command = Get-Item -LiteralPath $commandPath
    $commandLine = [string]$command.GetValue('')
    if ($entry.SubKeyCount -ne 1 -or $command.SubKeyCount -ne 0 -or
        $commandLine.IndexOf('"' + $legacyBat + '"', [StringComparison]::OrdinalIgnoreCase) -lt 0) {
        throw "Entry does not belong to the legacy client; no changes made: $menu"
    }
    if ($PSCmdlet.ShouldProcess($menu, 'Remove the legacy srvx Explorer entry')) {
        # Delete only the known leaf and its now-empty parent; never recurse.
        Remove-Item -LiteralPath $commandPath -Force
        Remove-Item -LiteralPath $menu -Force
        if (Test-Path -LiteralPath $menu) { throw "Entry was not removed: $menu" }
        Write-Output '[OK] Legacy Explorer entry removed.'
    }
}
