<#
.SYNOPSIS
  Checks the local SkillRadar stack and opens a small window when something
  needs attention.

.DESCRIPTION
  register-watchdog-task.ps1 schedules it every 30 minutes. It lives outside
  Docker because "Docker is not running" is the most common problem to report.

  - Nothing collected for 24 hours. Docker being off is fine for a while, so
    it is reported only once a day of postings has been missed.
  - Everything GET /v1/alerts reports: collection stopped, a platform failing,
    extraction or trends behind, companies deactivated.
  - A container that keeps restarting or is unhealthy.
  - No database backup for 48 hours. A backup older than 24 hours is started
    as soon as the database is up, so this only happens when it keeps failing
    or Docker stays off.

  A problem is shown once two checks in a row have seen it, then daily while
  it lasts. State and log are in %LOCALAPPDATA%\SkillRadar. The texts are
  English, or Chinese with WATCHDOG_LANG=zh in .env.

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\watchdog.ps1 -Show
  Prints what is wrong right now; opens no window and changes nothing.
#>
[CmdletBinding()]
param([switch]$Show, [string]$DataDir = (Join-Path $env:LOCALAPPDATA 'SkillRadar'))

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'watchdog-lib.ps1')
. (Join-Path $PSScriptRoot 'backup-dir.ps1')
$stateFile = Join-Path $DataDir 'watchdog.json'
$now = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()

function Write-Log([string]$Message) {
    if ($Show) { return }
    Add-Content -LiteralPath (Join-Path $DataDir 'watchdog.log') -Encoding UTF8 -Value ('{0}  {1}' -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $Message)
}

# Output of a docker command, or $null if it fails. The CLI can hang while
# Docker Desktop starts or stops, hence the time limit.
function Invoke-Docker([string]$Arguments) {
    $info = New-Object Diagnostics.ProcessStartInfo 'docker', $Arguments
    $info.UseShellExecute = $false; $info.CreateNoWindow = $true
    $info.RedirectStandardOutput = $true; $info.RedirectStandardError = $true
    try { $p = [Diagnostics.Process]::Start($info) } catch { return $null } # not installed
    $out = $p.StandardOutput.ReadToEndAsync(); $null = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit(20000)) { $p.Kill(); return $null }
    if ($p.ExitCode) { return $null }
    $out.GetAwaiter().GetResult()
}

# $null when Docker does not answer; an empty list when the stack was removed.
function Get-StackContainer {
    $ids = Invoke-Docker 'ps -aq --filter label=com.docker.compose.project=skillradar'
    if ($null -eq $ids) { return $null }
    if (-not $ids.Trim()) { return , @() }
    $format = '{{.Name}} {{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}} {{.RestartCount}}'
    $rows = Invoke-Docker "inspect -f `"$format`" $(-split $ids -join ' ')"
    if ($null -eq $rows) { return $null }
    , @($rows -split "`n" | Where-Object { $_.Trim() } | ForEach-Object {
            $name, $status, $health, $restarts = -split $_
            @{ service = $name -replace '^/skillradar-(.+)-\d+$', '$1'; status = $status; health = $health; restarts = [int]$restarts }
        })
}

# A setting from the stack's .env.
function Get-Setting([string]$Name, [string]$Default) {
    $file = Join-Path (Split-Path $PSScriptRoot -Parent) '.env'
    if ((Test-Path -LiteralPath $file) -and (Get-Content -LiteralPath $file -Raw) -match "(?m)^$Name=(\w+)") { return $Matches[1] }
    $Default
}

function Get-AlertReport([string]$Language) {
    Add-Type -AssemblyName System.Net.Http
    $handler = New-Object Net.Http.HttpClientHandler
    $handler.UseProxy = $false # a system-wide proxy would not reach localhost
    $http = New-Object Net.Http.HttpClient $handler
    $http.Timeout = [TimeSpan]::FromSeconds(20)
    $r = $http.GetAsync("http://127.0.0.1:$(Get-Setting 'INGESTION_PORT' 8081)/v1/alerts?lang=$Language").GetAwaiter().GetResult()
    $body = [Text.Encoding]::UTF8.GetString($r.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult())
    if (-not $r.IsSuccessStatusCode) { throw "HTTP $([int]$r.StatusCode) $($body.Trim())" }
    ConvertFrom-AlertReport $body
}

# Newest good dump and last run, from the files backup-db.ps1 leaves.
function Get-BackupInfo([string]$Dir) {
    $dump = Get-ChildItem -LiteralPath $Dir -Filter 'skillradar-*.dump' | Sort-Object LastWriteTimeUtc | Select-Object -Last 1
    $info = @{ newest = 0; attempt = $null }
    if ($dump) { $info.newest = ([DateTimeOffset]$dump.LastWriteTimeUtc).ToUnixTimeSeconds() }
    $log = Join-Path $Dir 'backup.log'
    if (Test-Path -LiteralPath $log) {
        $last = Get-Content -LiteralPath $log -Tail 50 -Encoding UTF8 | Select-String '^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d)  (OK|FAILED:) (.*)$' | Select-Object -Last 1
        if ($last) {
            $g = $last.Matches[0].Groups
            $info.attempt = @{ at = ([DateTimeOffset][datetime]$g[1].Value).ToUnixTimeSeconds(); ok = $g[2].Value -eq 'OK'; text = $g[3].Value }
        }
    }
    $info
}

# A film, a game or a presentation fills the screen: not now.
function Test-FullScreen {
    $shell = Add-Type -Name Shell -Namespace SkillRadar -PassThru -MemberDefinition '[DllImport("shell32.dll")] public static extern int SHQueryUserNotificationState(out int state);'
    $mode = 0
    $null = $shell::SHQueryUserNotificationState([ref]$mode)
    $mode -in 2, 3, 4 # busy, Direct3D full screen, presentation mode
}

# Opens the window in a process of its own, replacing one that is still open.
function Show-Problem([object[]]$Problems) {
    $open = Join-Path $DataDir 'window.pid'
    if ((Test-Path -LiteralPath $open) -and (Get-Content -LiteralPath $open -Raw) -match '^(\d+) (\d+)') {
        # The start time tells it from a later process with the same id.
        Get-Process -Id $Matches[1] -ErrorAction SilentlyContinue | Where-Object { $_.StartTime.Ticks -eq $Matches[2] } | Stop-Process -Force
    }
    $file = Join-Path $DataDir 'window.json'
    ConvertTo-Json -Depth 3 -InputObject @{
        header = Get-Text 'header' (Get-Date); startDocker = Get-Text 'startDocker'; close = Get-Text 'close'; problems = @($Problems)
    } | Set-Content -LiteralPath $file -Encoding UTF8
    $script = Join-Path $PSScriptRoot 'watchdog-window.ps1'
    $p = Start-Process powershell.exe -PassThru -WindowStyle Hidden -ArgumentList "-NoProfile -ExecutionPolicy Bypass -File `"$script`" -File `"$file`""
    "$($p.Id) $($p.StartTime.Ticks)" | Set-Content -LiteralPath $open
}

try {
    if (-not $Show) { New-Item -ItemType Directory -Force -Path $DataDir | Out-Null }
    $languages = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'watchdog-text.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    $language = Get-Setting 'WATCHDOG_LANG' 'en'
    if (-not $languages.$language) { $language = 'en' }
    $Text = $languages.$language

    $first = -not (Test-Path -LiteralPath $stateFile)
    $state = if ($first) { New-WatchdogState } else { ConvertFrom-WatchdogState (Get-Content -LiteralPath $stateFile -Raw -Encoding UTF8) }

    $containers = Get-StackContainer
    $report = $null; $why = ''
    if ($containers | Where-Object { $_.service -eq 'ingestion' -and $_.status -eq 'running' }) {
        try { $report = Get-AlertReport $language } catch { $why = $_.Exception.GetBaseException().Message }
    }
    $problems = @(Get-StackProblem $state $containers $report $why $now)

    $dir = Resolve-BackupDir ''
    $wanted = $env:SKILLRADAR_BACKUP_DIR -or (Test-Path -LiteralPath (Join-Path $PSScriptRoot 'backup-dir.local'))
    $backup = $null
    if (Test-Path -LiteralPath $dir) { $backup = Get-BackupInfo $dir } elseif ($wanted) { $backup = @{ newest = 0; attempt = $null } }
    if ($backup) {
        $problems += @(Get-BackupProblem $backup.newest $backup.attempt $dir $now)
        if (-not $Show -and (Test-BackupDue $backup.newest $backup.attempt $containers $now) -and
            (Get-ScheduledTask -TaskName 'SkillRadar DB Backup' -ErrorAction SilentlyContinue | Where-Object State -eq 'Ready')) {
            Start-ScheduledTask -TaskName 'SkillRadar DB Backup'
            Write-Log 'started the overdue backup'
        }
    }

    if ($Show) {
        $running = @($containers | Where-Object { $_.status -eq 'running' })
        if ($null -eq $containers) { Get-Text 'showDockerOff' } else { Get-Text 'showDocker' $running.Count }
        if ($state.last_success) { Get-Text 'showCollected' (Format-Age ($now - $state.last_success)) } else { Get-Text 'showNotCollected' }
        if ($backup -and $backup.newest) { Get-Text 'showBackup' (Format-Age ($now - $backup.newest)) $dir } else { Get-Text 'showNoBackup' }
        if (-not $problems) { Get-Text 'showNoProblem' }
        foreach ($p in $problems) { "`n* $($p.title)`n  $($p.detail)" }
        exit 0
    }

    # Shows on the first run that the window works.
    if ($first) { $problems += @{ key = 'hello'; once = $true; title = Get-Text 'helloTitle'; detail = Get-Text 'helloDetail' } }
    $window = @(Step-Watchdog $state $problems $now)
    if ($window -and -not (Test-FullScreen)) {
        Show-Problem $window
        foreach ($p in $window) { $state.shown[$p.key] = $now; Write-Log "shown: $($p.title)" }
    }
    ConvertTo-Json -InputObject $state -Depth 4 | Set-Content -LiteralPath "$stateFile.new" -Encoding UTF8
    Move-Item -LiteralPath "$stateFile.new" -Destination $stateFile -Force
}
catch {
    Write-Log "FAILED: $($_.Exception.Message) ($($_.InvocationInfo.ScriptName):$($_.InvocationInfo.ScriptLineNumber))"
    if ($Show) { throw }
    exit 1
}
