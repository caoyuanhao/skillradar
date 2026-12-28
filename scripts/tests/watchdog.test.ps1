# Tests for the watchdog's decisions. No test framework, so it runs on any
# Windows machine: powershell -NoProfile -ExecutionPolicy Bypass -File scripts\tests\watchdog.test.ps1
$ErrorActionPreference = 'Stop'
$scripts = Split-Path $PSScriptRoot -Parent
. (Join-Path $scripts 'watchdog-lib.ps1')

$script:failed = 0; $script:passed = 0
function Assert-Equal($Expected, $Actual, [string]$What) {
    $e = ConvertTo-Json -InputObject $Expected -Compress -Depth 5
    $a = ConvertTo-Json -InputObject $Actual -Compress -Depth 5
    if ($e -ceq $a) { $script:passed++ } else { $script:failed++; Write-Host "FAIL $What`n  expected $e`n  got      $a" }
}
# What follows expects the English texts.
$languages = Get-Content -LiteralPath (Join-Path $scripts 'watchdog-text.json') -Raw -Encoding UTF8 | ConvertFrom-Json
$Text = $languages.en
function Get-Key($Problems) { , @($Problems | Where-Object { $_ } | ForEach-Object { $_.key }) }

$now = 1798459200 # 2026-12-28 12:00 UTC
$min = 60; $hour = 3600; $day = 86400
$quiet = @{ last_success = $now - $min; alerts = @() }
function New-Container($Service, $Status = 'running', $Health = 'none', $Restarts = 0) {
    @{ service = $Service; status = $Status; health = $Health; restarts = $Restarts }
}
$up = @((New-Container 'ingestion'), (New-Container 'postgres' 'running' 'healthy'))

# --- Format-Age
Assert-Equal '90 minutes' (Format-Age (90 * $min + 59)) 'age in minutes'
Assert-Equal '2 hours' (Format-Age (2 * $hour)) 'age in hours'
Assert-Equal '47 hours' (Format-Age (2 * $day - 1)) 'age just below two days'
Assert-Equal '2 days' (Format-Age (2 * $day)) 'age in days'

# --- ConvertFrom-AlertReport: the example of TestAlertsReplyFormat in ingestion/internal/api/api_test.go
$r = ConvertFrom-AlertReport ('{"checked_at":"2026-12-28T12:00:00Z","last_success_at":"2026-12-28T11:00:00Z","alerts":[{"key":"deactivated:2026-12-27",' +
    '"title":"1 company deactivated on 27 December","detail":"Its job board is gone (404), so syncing stopped and the open jobs were closed: Z\u00fcrich AG. No action needed.","once":true}]}')
Assert-Equal ($now - $hour) $r.last_success 'last success as unix time'
Assert-Equal 1 $r.alerts.Count 'one alert'
Assert-Equal 'deactivated:2026-12-27' $r.alerts[0].key 'alert key'
Assert-Equal '1 company deactivated on 27 December' $r.alerts[0].title 'alert title'
Assert-Equal $true $r.alerts[0].detail.EndsWith("were closed: Z$([char]0xFC)rich AG. No action needed.") 'alert detail'
Assert-Equal $true $r.alerts[0].once 'alert is news'
$r = ConvertFrom-AlertReport '{"checked_at":"2026-12-28T12:00:00Z","last_success_at":null,"alerts":[]}'
Assert-Equal 0 $r.last_success 'never synced'
Assert-Equal 0 $r.alerts.Count 'no alerts'
$threw = $false
try { ConvertFrom-AlertReport '{"error":"query failed"}' } catch { $threw = $true }
Assert-Equal $true $threw 'anything else is not a report'

# --- Get-StackProblem: collection
$s = New-WatchdogState
Assert-Equal @() (Get-Key (Get-StackProblem $s $up $quiet '' $now)) 'all well'
Assert-Equal ($now - $min) $s.last_success 'remembers the last success'
$alert = @{ key = 'trends'; title = 't'; detail = 'd'; once = $false }
Assert-Equal @('trends') (Get-Key (Get-StackProblem $s $up @{ last_success = $now; alerts = @($alert) } '' $now)) 'passes the alerts on'

$s = New-WatchdogState; $s.last_success = $now - $day + 1
Assert-Equal @() (Get-Key (Get-StackProblem $s $null $null '' $now)) 'Docker off for less than a day'
$s.last_success = $now - 3 * $day
$p = @(Get-StackProblem $s $null $null '' $now)
Assert-Equal @('collection') (Get-Key $p) 'Docker off for days'
Assert-Equal 'No postings collected for 3 days' $p[0].title 'says for how long'
Assert-Equal 'start-docker' $p[0].action 'offers to start Docker'
$p = @(Get-StackProblem $s @((New-Container 'ingestion' 'exited')) $null '' $now)
Assert-Equal @('collection') (Get-Key $p) 'collector stopped for days'
Assert-Equal $null $p[0].action 'Docker is on already'
Assert-Equal @('collection') (Get-Key (Get-StackProblem $s @() $null '' $now)) 'stack removed'
Assert-Equal @() (Get-Key (Get-StackProblem (New-WatchdogState) $null $null '' $now)) 'never collected anything'

$p = @(Get-StackProblem (New-WatchdogState) $up $null 'HTTP 500 {"error":"query failed"}' $now)
Assert-Equal @('collector') (Get-Key $p) 'collector does not answer'
Assert-Equal $true $p[0].detail.StartsWith('HTTP 500 {"error":"query failed"}. ') 'says why'

# --- Get-StackProblem: containers
$s = New-WatchdogState
function Test-Judge($Status, $Health, $Restarts) { Get-Key (Get-StackProblem $s ($up + (New-Container 'judge' $Status $Health $Restarts)) $quiet '' $now) }
Assert-Equal @() (Test-Judge 'running' 'none' 4) 'restarts before the first check do not count'
Assert-Equal @('container:judge') (Test-Judge 'running' 'none' 5) 'restarted since the last check'
Assert-Equal @() (Test-Judge 'running' 'none' 5) 'stable again'
Assert-Equal @() (Test-Judge 'running' 'none' 0) 'recreated'
Assert-Equal @('container:judge') (Test-Judge 'restarting' 'none' 0) 'waiting for the next restart'
Assert-Equal @('container:judge') (Test-Judge 'running' 'unhealthy' 0) 'unhealthy'
Assert-Equal @() (Test-Judge 'running' 'starting' 0) 'starting'
Assert-Equal @() (Test-Judge 'exited' 'none' 0) 'stopped by hand'
Assert-Equal @('container:ingestion') (Get-Key (Get-StackProblem $s @((New-Container 'ingestion' 'restarting')) $null '' $now)) 'one problem for a crashing collector'

# --- Test-BackupDue
$ok = @{ at = $now - 25 * $hour; ok = $true; text = 'skillradar-20261227-110000.dump (40 MB, 30 tables with data, 9s)' }
$off = @{ at = $now - $hour; ok = $false; text = 'Docker is not running' }
Assert-Equal $true (Test-BackupDue ($now - 25 * $hour) $ok $up $now) 'older than a day'
Assert-Equal $false (Test-BackupDue ($now - 23 * $hour) $ok $up $now) 'fresh enough'
Assert-Equal $true (Test-BackupDue 0 $null $up $now) 'the first one'
Assert-Equal $false (Test-BackupDue 0 $null $null $now) 'Docker off'
Assert-Equal $false (Test-BackupDue 0 $null @((New-Container 'postgres' 'running' 'starting')) $now) 'database not ready'
Assert-Equal $true (Test-BackupDue ($now - 2 * $day) $off $up $now) 'Docker was off, now it is on'
Assert-Equal $false (Test-BackupDue ($now - 2 * $day) @{ at = $now - 5 * $hour; ok = $false; text = 'pg_dump failed (exit 1)' } $up $now) 'failed 5 hours ago'
Assert-Equal $true (Test-BackupDue ($now - 2 * $day) @{ at = $now - 6 * $hour; ok = $false; text = 'pg_dump failed (exit 1)' } $up $now) 'failed 6 hours ago'

# --- Get-BackupProblem
Assert-Equal @() (Get-Key (Get-BackupProblem ($now - 2 * $day + 1) $off 'D:\b' $now)) 'not worth a word yet'
$p = @(Get-BackupProblem ($now - 3 * $day) $off 'D:\b' $now)
Assert-Equal 'No database backup for 3 days' $p[0].title 'backup age'
Assert-Equal 'Docker was not running at the last attempt. The backup is caught up by itself once Docker is on.' $p[0].detail 'Docker was off'
$p = @(Get-BackupProblem ($now - 3 * $day) @{ at = $now; ok = $false; text = 'pg_dump failed (exit 1)' } 'D:\b' $now)
Assert-Equal 'The last attempt failed: pg_dump failed (exit 1).' $p[0].detail 'backup failed'
$p = @(Get-BackupProblem ($now - 3 * $day) $ok 'D:\b' $now)
Assert-Equal $true $p[0].detail.StartsWith('It has not run since.') 'backup not run'
$p = @(Get-BackupProblem 0 $null 'D:\b' $now)
Assert-Equal 'There is no database backup' $p[0].title 'no backup at all'

# --- Step-Watchdog. Each call is one check; what it returns is shown.
$lasting = @{ key = 'trends'; title = 't' }; $other = @{ key = 'backup'; title = 'b' }; $news = @{ key = 'deactivated:2026-12-27'; once = $true }
function Step($Problems, $At) {
    $shown = @(Step-Watchdog $s $Problems $At)
    foreach ($p in $shown) { $s.shown[$p.key] = $At }
    Get-Key $shown
}
$s = New-WatchdogState
Assert-Equal @() (Step @() $now) 'nothing wrong'
Assert-Equal @() (Step @($lasting) ($now += 30 * $min)) 'seen once'
Assert-Equal @('trends') (Step @($lasting) ($now += 30 * $min)) 'seen twice'
Assert-Equal @() (Step @($lasting) ($now += 30 * $min)) 'shown already'
Assert-Equal @() (Step @($lasting, $other) ($now += 30 * $min)) 'another one, seen once'
Assert-Equal @('trends', 'backup') (Step @($lasting, $other) ($now += 30 * $min)) 'the window lists everything that lasts'
for ($i = 0; $i -lt 47; $i++) { $now += 30 * $min; Assert-Equal @() (Step @($lasting) $now) 'quiet for a day' }
Assert-Equal @('trends') (Step @($lasting) ($now += 30 * $min)) 'reminds after a day'
Assert-Equal @() (Step @() ($now += 30 * $min)) 'solved'
Assert-Equal @() (Step @($other) ($now += 30 * $min)) 'back, seen once'
Assert-Equal @() (Step @($other) ($now += 9 * $hour)) 'asleep in between: starts counting again'
Assert-Equal @('backup') (Step @($other) ($now += 30 * $min)) 'still there'
Assert-Equal @('deactivated:2026-12-27') (Step @($news) ($now += 30 * $min)) 'news is told at once'
for ($i = 0; $i -lt 7; $i++) { $now += $day; Assert-Equal @() (Step @($news) $now) 'and only once' }
Assert-Equal @() (Step @() ($now += 4 * $day)) 'nothing any more'
Assert-Equal 0 $s.shown.Count 'forgets what is long over'

# A window that could not be shown is tried again.
$s = New-WatchdogState
$null = Step-Watchdog $s @($lasting) $now
Assert-Equal @('trends') (Get-Key (Step-Watchdog $s @($lasting) ($now + 30 * $min))) 'not shown (full screen)'
Assert-Equal @('trends') (Step @($lasting) ($now + 60 * $min)) 'shown at the next check'

# --- ConvertFrom-WatchdogState
$s.last_success = $now; $s.restarts['core-api'] = 3
$back = ConvertFrom-WatchdogState (ConvertTo-Json -InputObject $s -Depth 4)
foreach ($key in $s.Keys) { Assert-Equal $s[$key] $back[$key] "state survives being saved: $key" }
foreach ($json in '', 'null', '[]', '{"checked_at":', '{"seen":null}') {
    Assert-Equal 0 (ConvertFrom-WatchdogState $json).seen.Count "unreadable state: $json"
}

# --- watchdog-text.json: both languages have every text, with the same blanks.
$names = @($languages.en.PSObject.Properties.Name)
Assert-Equal $names @($languages.zh.PSObject.Properties.Name) 'texts in both languages'
foreach ($name in $names) {
    $en = $languages.en.$name; $zh = $languages.zh.$name
    Assert-Equal @([regex]::Matches($en, '\{\d') | ForEach-Object Value) @([regex]::Matches($zh, '\{\d') | ForEach-Object Value) "blanks of $name"
    Assert-Equal $true ($zh -match '[\u4e00-\u9fff]' -and $en -notmatch '[^\x00-\x7F]') "$name is translated"
}
$source = (Get-ChildItem $scripts -Filter 'watchdog*.ps1' | Get-Content -Raw) -join "`n"
$used = @([regex]::Matches($source, "Get-Text '(\w+)'|\`$what = '(\w+)'") | ForEach-Object { $_.Groups[1].Value + $_.Groups[2].Value } | Sort-Object -Unique)
Assert-Equal @($names | Sort-Object) $used 'every text is used, and every one used exists'
$Text = $languages.zh
Assert-Equal "3 $([char]0x5929)" (Format-Age (3 * $day)) 'days in Chinese'
$s = New-WatchdogState; $s.last_success = $now - 3 * $day
$p = @(Get-StackProblem $s $null $null '' $now)
Assert-Equal $true $p[0].title.Contains("3 $([char]0x5929)") 'blanks are filled in Chinese'

# --- Every script parses in this PowerShell.
foreach ($file in Get-ChildItem $scripts -Filter *.ps1) {
    $errors = $null
    $null = [Management.Automation.Language.Parser]::ParseFile($file.FullName, [ref]$null, [ref]$errors)
    Assert-Equal @() @($errors | ForEach-Object { "$_" }) "$($file.Name) parses"
}

Write-Host "$script:passed passed, $script:failed failed"
exit [int]($script:failed -gt 0)
