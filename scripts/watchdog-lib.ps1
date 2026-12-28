# The decisions of watchdog.ps1: no I/O, so tests/watchdog.test.ps1 can cover
# them. Times are unix seconds. A problem is @{ key; title; detail; once } like
# an alert of GET /v1/alerts, plus an optional action for the window. The
# caller sets $Text to one language of watchdog-text.json.

$script:Hour = 3600
$script:Day = 86400

# A text with its {0}, {1} filled in from the further arguments.
function Get-Text([string]$Name) {
    [string]::Format([Globalization.CultureInfo]::InvariantCulture, $Text.$Name, [object[]]$args)
}

function Format-Age([long]$Seconds) {
    if ($Seconds -lt 2 * $script:Hour) { return Get-Text 'minutes' ([math]::Floor($Seconds / 60)) }
    if ($Seconds -lt 2 * $script:Day) { return Get-Text 'hours' ([math]::Floor($Seconds / $script:Hour)) }
    return Get-Text 'days' ([math]::Floor($Seconds / $script:Day))
}

function New-WatchdogState { @{ checked_at = 0; last_success = 0; restarts = @{}; seen = @{}; shown = @{} } }

# State saved as JSON; anything unreadable starts afresh.
function ConvertFrom-WatchdogState([string]$Json) {
    $state = New-WatchdogState
    try { $saved = $Json | ConvertFrom-Json } catch { return $state }
    foreach ($key in @($state.Keys)) {
        $value = $saved.$key
        if ($state[$key] -is [hashtable]) { foreach ($p in $value.PSObject.Properties) { $state[$key][$p.Name] = $p.Value } }
        elseif ($value) { $state[$key] = $value }
    }
    $state
}

# The answer of GET /v1/alerts.
function ConvertFrom-AlertReport([string]$Json) {
    $r = $Json | ConvertFrom-Json
    if ($null -eq $r.alerts) { throw "not an alert report: $Json" }
    @{
        last_success = $(if ($r.last_success_at) { ([DateTimeOffset]$r.last_success_at).ToUnixTimeSeconds() } else { 0 })
        alerts       = @(foreach ($a in $r.alerts) { @{ key = $a.key; title = $a.title; detail = $a.detail; once = $a.once } })
    }
}

# What is wrong with the stack.
#   Containers  $null when Docker does not answer, else @{ service; status; health; restarts } each
#   Report      the answer of GET /v1/alerts, or $null
#   ReportError why there is no answer
# Remembers in $State what the next check needs: Docker being off is worth a
# word only after a day without collection, and then nothing but this script
# knows when that was.
function Get-StackProblem([hashtable]$State, $Containers, $Report, [string]$ReportError, [long]$Now) {
    $collector = @($Containers | Where-Object { $_.service -eq 'ingestion' -and $_.status -in 'running', 'restarting' })
    if ($Report) {
        if ($Report.last_success) { $State.last_success = $Report.last_success }
        $Report.alerts
    }
    elseif ($collector.Count) {
        if ($collector[0].status -eq 'running') {
            @{ key = 'collector'; title = Get-Text 'collectorTitle'; detail = Get-Text 'collectorDetail' $ReportError }
        }
    }
    elseif ($State.last_success -and $Now - $State.last_success -ge $script:Day) {
        $p = @{ key = 'collection'; title = Get-Text 'collectionTitle' (Format-Age ($Now - $State.last_success)) }
        if ($null -eq $Containers) { $p.detail = Get-Text 'collectionDockerOff'; $p.action = 'start-docker' }
        else { $p.detail = Get-Text 'collectionStopped' }
        $p
    }

    foreach ($c in $Containers) {
        # Docker restarts a crashed container by itself; stopped ones were stopped by hand.
        $before = $State.restarts[$c.service]
        $State.restarts[$c.service] = $c.restarts
        $what = $null
        if ($c.status -in 'restarting', 'dead' -or ($null -ne $before -and $c.restarts -gt $before)) { $what = 'containerRestarting' }
        elseif ($c.status -eq 'running' -and $c.health -eq 'unhealthy') { $what = 'containerUnhealthy' }
        if ($what) { @{ key = "container:$($c.service)"; title = Get-Text $what $c.service; detail = Get-Text 'containerDetail' $c.service } }
    }
}

# Backups run daily, but only while Docker is up, and a failed one is not
# repeated before the next day. So a late one is started as soon as the
# database is there; after a real failure (disk full, ...) not again for 6 h.
#   Newest   time of the newest good dump, 0 if there is none
#   Attempt  the last run in backup.log: @{ at; ok; text }, or $null
function Test-BackupDue([long]$Newest, $Attempt, $Containers, [long]$Now) {
    $db = @($Containers | Where-Object { $_.service -eq 'postgres' -and $_.status -eq 'running' -and $_.health -eq 'healthy' })
    if (-not $db.Count -or $Now - $Newest -lt $script:Day) { return $false }
    if ($Attempt -and -not $Attempt.ok -and $Attempt.text -notmatch 'Docker is not running') { return $Now - $Attempt.at -ge 6 * $script:Hour }
    return $true
}

function Get-BackupProblem([long]$Newest, $Attempt, [string]$Dir, [long]$Now) {
    if ($Now - $Newest -lt 2 * $script:Day) { return }
    $p = @{ key = 'backup'; title = Get-Text 'backupTitle' (Format-Age ($Now - $Newest)) }
    if (-not $Newest) { $p.title = Get-Text 'backupNoneTitle'; $p.detail = Get-Text 'backupNone' $Dir }
    elseif (-not $Attempt -or $Attempt.ok) { $p.detail = Get-Text 'backupNotRun' }
    elseif ($Attempt.text -match 'Docker is not running') { $p.detail = Get-Text 'backupDockerOff' }
    else { $p.detail = Get-Text 'backupFailed' $Attempt.text }
    $p
}

# One check: which problems to put in the window now (nothing: stay quiet).
# A state must be seen by two checks in a row, because a wake-up or a restart
# clears itself up by the second one, and is repeated daily while it lasts.
# News is told once. The caller records in $State.shown what it did show.
function Step-Watchdog([hashtable]$State, [object[]]$Problems, [long]$Now, [int]$Interval = 1800) {
    if ($Now - $State.checked_at -gt 2.5 * $Interval) { $State.seen = @{} } # asleep or off in between
    $State.checked_at = $Now
    $seen = @{}
    foreach ($p in $Problems) { $seen[$p.key] = 1 + [int]$State.seen[$p.key] }
    $State.seen = $seen
    # Kept longer than the 7 days that news stays in the list.
    foreach ($key in @($State.shown.Keys)) { if ($Now - $State.shown[$key] -gt 10 * $script:Day) { $State.shown.Remove($key) } }

    $lasting = @($Problems | Where-Object { -not $_.once -and $seen[$_.key] -ge 2 })
    $news = @($Problems | Where-Object { $_.once -and -not $State.shown.ContainsKey($_.key) })
    $due = @($lasting | Where-Object { $Now - [long]$State.shown[$_.key] -ge $script:Day })
    if ($due.Count + $news.Count) { $lasting + $news }
}
