# Manually capture real plugin editors on Windows. Requires SkellCore Quick4,
# Visual Studio Developer PowerShell, Git, Python, CMake, Ninja and JUCE.
# Does NOT run automatically when opening SkellyHub.
param(
    [ValidateSet('skell-master-vst','skelltune-mini','skell-flang-vst','skell-silence-vst','skell-deesser-vst','skell-preset-vst','skell-fan-vst')]
    [string[]]$Plugins = @('skell-master-vst','skelltune-mini','skell-flang-vst'),
    [string]$CorePath = "$HOME\Skelly\skellcore-vst-template",
    [string]$Workspace = "$HOME\Skelly\Quick4",
    [switch]$Offline
)
$ErrorActionPreference = 'Stop'
$runner = Join-Path $CorePath 'quick4.ps1'
if (-not (Test-Path -LiteralPath $runner -PathType Leaf)) {
    throw "Quick4 source not found at $runner. Clone skellcore-vst-template at feat/quick4-persistent-local-workspace-20261114 or provide -CorePath."
}
$failed = @()
foreach ($name in $Plugins) {
    Write-Host "Quick4: compiling and capturing actual $name editor..."
    if ($Offline) { & $runner -Plugin $name -Workspace $Workspace -Offline -Jobs 1 }
    else { & $runner -Plugin $name -Workspace $Workspace -Jobs 1 }
    if ($LASTEXITCODE -ne 0) { $failed += $name; Write-Warning "Quick4 FAILED for $name" }
    else { Write-Host "Verified capture: $(Join-Path $Workspace "captures\$name")" }
}
if ($failed.Count -gt 0) { throw "Quick4 failed: $($failed -join ', '). No placeholder images were substituted." }
Write-Host 'Quick4 done. In SkellyHub Settings, select Rescan Quick4 screenshots.'
