# Windows-only, opt-in performance measurement of SkellyHub's Go backend.
# The Edge window is a separate process and is NOT included in these numbers.
# Usage: powershell -ExecutionPolicy Bypass -File .\scripts\Measure-SkellyHub.ps1 -ExePath .\SkellyHub.exe
param(
    [string]$ExePath = (Join-Path $PSScriptRoot '..\SkellyHub.exe'),
    [ValidateRange(5,120)][int]$SampleSeconds = 15,
    [string]$OutputPath = (Join-Path (Get-Location).Path 'SkellyHub_Windows_Backend_Profile.json')
)
$ErrorActionPreference = 'Stop'
$fullExe = (Resolve-Path -LiteralPath $ExePath).Path
$work = Join-Path $env:TEMP ("skellyhub-profile-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work -Force | Out-Null
$outFile = Join-Path $work 'stdout.txt'
$errFile = Join-Path $work 'stderr.txt'
$hub = $null
$url = $null
$csrf = $null
try {
    $hub = Start-Process -FilePath $fullExe -ArgumentList '-headless' -PassThru -WindowStyle Hidden -RedirectStandardOutput $outFile -RedirectStandardError $errFile
    $deadline = (Get-Date).AddSeconds(15)
    while ((Get-Date) -lt $deadline) {
        if ($hub.HasExited) { throw "SkellyHub quit during startup: $(Get-Content -LiteralPath $errFile -Raw -ErrorAction SilentlyContinue)" }
        if (Test-Path -LiteralPath $outFile) {
            $line = Get-Content -LiteralPath $outFile -ErrorAction SilentlyContinue | Select-Object -First 1
            if ($line -match '^http://127\.0\.0\.1:\d+/$') { $url = $line; break }
        }
        Start-Sleep -Milliseconds 200
    }
    if (-not $url) { throw 'SkellyHub local server did not start within 15 seconds' }
    $boot = Invoke-RestMethod -Uri ($url + 'api/boot') -TimeoutSec 5
    $csrf = $boot.csrf
    $health = Invoke-RestMethod -Uri ($url + 'api/diagnostics') -TimeoutSec 5
    $before = Get-Process -Id $hub.Id -ErrorAction Stop
    $startCpu = [double]$before.CPU
    $start = Get-Date
    $peakSet = [double]$before.WorkingSet64
    for ($i = 0; $i -lt $SampleSeconds; $i++) {
        Start-Sleep -Seconds 1
        $current = Get-Process -Id $hub.Id -ErrorAction Stop
        if ([double]$current.WorkingSet64 -gt $peakSet) { $peakSet = [double]$current.WorkingSet64 }
    }
    $after = Get-Process -Id $hub.Id -ErrorAction Stop
    $elapsed = ((Get-Date) - $start).TotalSeconds
    $cpuSeconds = [Math]::Max(0, [double]$after.CPU - $startCpu)
    $normalizedCpu = if ($elapsed -gt 0) { 100 * $cpuSeconds / ($elapsed * [Environment]::ProcessorCount) } else { 0 }
    $report = [ordered]@{
        hub_version = $health.hub_version
        recorded_utc = (Get-Date).ToUniversalTime().ToString('o')
        sample_seconds = [Math]::Round($elapsed,1)
        backend_cpu_percent_of_total_machine = [Math]::Round($normalizedCpu,3)
        backend_cpu_seconds = [Math]::Round($cpuSeconds,3)
        backend_peak_working_set_mb = [Math]::Round($peakSet / 1MB,1)
        backend_end_working_set_mb = [Math]::Round([double]$after.WorkingSet64 / 1MB,1)
        backend_go_heap_mb = $health.go_heap_mb
        backend_goroutines = $health.go_goroutines
        installed_count = $health.installed_count
        missing_plugins = $health.missing_plugins
        scope = 'Idle Go backend only, started with -headless; does NOT include Microsoft Edge UI or FL Studio'
    }
    $report | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $OutputPath -Encoding UTF8
    Write-Host "SkellyHub backend performance report saved to: $OutputPath"
    $report | Format-List
}
finally {
    if ($url -and $csrf) {
        try { Invoke-RestMethod -Uri ($url + 'api/quit') -Method Post -ContentType 'application/json' -Body '{}' -Headers @{ 'X-Skelly-Hub-Token' = $csrf } -TimeoutSec 5 | Out-Null } catch { }
    }
    if ($hub) {
        try { $hub.Refresh(); if (-not $hub.HasExited) { Stop-Process -Id $hub.Id -Force -ErrorAction SilentlyContinue } } catch { }
    }
    Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}
