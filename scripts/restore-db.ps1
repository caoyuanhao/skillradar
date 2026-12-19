<#
.SYNOPSIS
  Restore a SkillRadar backup into a database (default: a scratch database).

.DESCRIPTION
  By default restores into 'skillradar_restore_check' and compares row counts
  of every table with the live 'skillradar' database: a restore drill that
  proves the backup is usable. Restoring over the live database requires
  -Target skillradar -Force, and the services using it should be stopped.

.EXAMPLE
  scripts\restore-db.ps1                       # newest dump -> scratch DB, compare, drop
  scripts\restore-db.ps1 -Keep                 # ... and keep the scratch DB
  scripts\restore-db.ps1 -File D:\backups\x.dump -Target skillradar -Force
#>
[CmdletBinding()]
param(
    [string]$File,
    [string]$BackupDir,
    [string]$Target = 'skillradar_restore_check',
    [string]$Source = 'skillradar',
    [switch]$Force,
    [switch]$Keep,
    [string]$User = 'skillradar',
    [string]$Password = 'skillradar',
    [string]$Network = 'skillradar_default',
    [string]$DbHost = 'postgres',
    [string]$Image = 'pgvector/pgvector:0.8.7-pg16-trixie'
)

# Where dumps go: -BackupDir, else $env:SKILLRADAR_BACKUP_DIR, else the first
# line of scripts\backup-dir.local (git-ignored, so a personal path never
# lands in the repo), else a "skillradar-backups" folder next to the repo.
. (Join-Path $PSScriptRoot 'backup-dir.ps1')
$BackupDir = Resolve-BackupDir $BackupDir

$ErrorActionPreference = 'Stop'

if (-not $File) {
    $latest = Get-ChildItem -LiteralPath $BackupDir -Filter 'skillradar-*.dump' | Sort-Object Name -Descending | Select-Object -First 1
    if (-not $latest) { throw "No dumps found in $BackupDir" }
    $File = $latest.FullName
}
$File = (Resolve-Path -LiteralPath $File).Path
if ($Target -eq $Source -and -not $Force) {
    throw "Refusing to overwrite the live database '$Source' without -Force (stop the services first)."
}

$dir = Split-Path -Parent $File
$leaf = Split-Path -Leaf $File
$mount = "type=bind,source=$dir,target=/backup"

function Invoke-Psql([string]$Db, [string]$Sql) {
    $out = & docker run --rm --network $Network -e "PGPASSWORD=$Password" $Image `
        psql -h $DbHost -U $User -d $Db -v ON_ERROR_STOP=1 -At -c $Sql
    if ($LASTEXITCODE -ne 0) { throw "psql failed on $Db (exit $LASTEXITCODE): $Sql" }
    return $out
}

Write-Host "Restoring $leaf -> $Target"
Invoke-Psql 'postgres' "DROP DATABASE IF EXISTS $Target WITH (FORCE)" | Out-Null
Invoke-Psql 'postgres' "CREATE DATABASE $Target" | Out-Null

$started = Get-Date
& docker run --rm --network $Network -e "PGPASSWORD=$Password" --mount $mount $Image `
    pg_restore -h $DbHost -U $User -d $Target --no-owner --exit-on-error "/backup/$leaf"
if ($LASTEXITCODE -ne 0) { throw "pg_restore failed (exit $LASTEXITCODE)" }
Write-Host ("Restored in {0}s" -f [math]::Round(((Get-Date) - $started).TotalSeconds))

if ($Target -ne $Source) {
    # Compare exact row counts for every table in the service schemas.
    $countSql = @"
SELECT string_agg(format('%s.%s=%s', s, t, (xpath('/row/c/text()',
       query_to_xml(format('SELECT count(*) AS c FROM %I.%I', s, t), false, true, '')))[1]::text), ' ' ORDER BY s, t)
FROM (SELECT table_schema s, table_name t FROM information_schema.tables
      WHERE table_type = 'BASE TABLE' AND table_schema IN ('ingestion','skills','core','practice','interview')) x
"@
    $restored = (Invoke-Psql $Target $countSql) -split ' '
    $live = (Invoke-Psql $Source $countSql) -split ' '
    $restoredMap = @{}; foreach ($kv in $restored) { if ($kv) { $p = $kv -split '='; $restoredMap[$p[0]] = [long]$p[1] } }
    $ok = $true
    foreach ($kv in $live) {
        if (-not $kv) { continue }
        $p = $kv -split '='
        $r = $restoredMap[$p[0]]
        $mark = if ($r -eq [long]$p[1]) { 'ok' } elseif ($r -le [long]$p[1]) { 'older' } else { 'MISMATCH' }
        if ($mark -eq 'MISMATCH') { $ok = $false }
        '{0,-32} live={1,9}  restored={2,9}  {3}' -f $p[0], $p[1], $r, $mark
    }
    Write-Host '("older" = rows added to the live DB after the dump was taken; expected)'
    if (-not $Keep) {
        Invoke-Psql 'postgres' "DROP DATABASE $Target WITH (FORCE)" | Out-Null
        Write-Host "Dropped $Target"
    }
    if (-not $ok) { exit 1 }
}
exit 0
