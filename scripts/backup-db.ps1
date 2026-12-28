<#
.SYNOPSIS
  Back up the SkillRadar Postgres database to a local folder.

.DESCRIPTION
  Runs pg_dump (custom format, compressed) in a throw-away container that uses
  the same image as the database, so client and server versions always match.
  The dump is written straight to the backup folder via a bind mount (no
  PowerShell pipeline, which would corrupt binary data in Windows PowerShell),
  verified with pg_restore --list, and only then renamed to its final name.
  The newest -Keep dumps are kept; older ones are deleted.

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\backup-db.ps1
#>
[CmdletBinding()]
param(
    [string]$BackupDir,
    [int]$Keep = 7,
    [string]$Database = 'skillradar',
    [string]$User = 'skillradar',
    [string]$Password = 'skillradar',
    [string]$Network = 'skillradar_default',
    [string]$DbHost = 'postgres',
    [string]$Image = 'pgvector/pgvector:0.8.7-pg16-trixie'
)

$ErrorActionPreference = 'Stop'

# Where dumps go: -BackupDir, else $env:SKILLRADAR_BACKUP_DIR, else the first
# line of scripts\backup-dir.local (git-ignored, so a personal path never
# lands in the repo), else a "skillradar-backups" folder next to the repo.
. (Join-Path $PSScriptRoot 'backup-dir.ps1')
$BackupDir = Resolve-BackupDir $BackupDir
New-Item -ItemType Directory -Force -Path $BackupDir | Out-Null
$logFile = Join-Path $BackupDir 'backup.log'

function Write-Log([string]$Message) {
    $line = '{0}  {1}' -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), $Message
    Write-Host $line
    Add-Content -Path $logFile -Value $line -Encoding UTF8
}

# A dump on the database's own disk does not survive that disk failing.
function Get-DiskNumber([string]$Path) {
    try {
        $letter = (Get-Item -LiteralPath $Path -ErrorAction Stop).PSDrive.Name
        return (Get-Partition -DriveLetter $letter -ErrorAction Stop).DiskNumber
    } catch { return $null }
}
function Get-DockerDataDir {
    $settings = Join-Path $env:APPDATA 'Docker\settings-store.json'
    if (Test-Path -LiteralPath $settings) {
        $dir = (Get-Content -LiteralPath $settings -Raw | ConvertFrom-Json).CustomWslDistroDir
        if ($dir) { return $dir }
    }
    return Join-Path $env:LOCALAPPDATA 'Docker\wsl'
}
$dockerDir = Get-DockerDataDir
$backupDisk = Get-DiskNumber $BackupDir
$dockerDisk = Get-DiskNumber $dockerDir
if ($null -ne $backupDisk -and $backupDisk -eq $dockerDisk) {
    Write-Log "WARNING: $BackupDir is on the same physical disk ($backupDisk) as Docker's data ($dockerDir); one disk failure loses both"
}

$mount = "type=bind,source=$BackupDir,target=/backup"
$started = Get-Date
try {
    & docker info --format '{{.ServerVersion}}' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Docker is not running' }
    & docker network inspect $Network --format '{{.Name}}' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Docker network '$Network' not found (is the compose stack up?)" }

    $name = 'skillradar-{0}.dump' -f (Get-Date -Format 'yyyyMMdd-HHmmss')
    $partial = "$name.partial"

    & docker run --rm --network $Network -e "PGPASSWORD=$Password" --mount $mount $Image `
        pg_dump -h $DbHost -U $User -d $Database --format=custom --compress=6 --file "/backup/$partial"
    if ($LASTEXITCODE -ne 0) { throw "pg_dump failed (exit $LASTEXITCODE)" }

    # A dump that pg_restore cannot read is not a backup.
    $entries = & docker run --rm --mount $mount $Image pg_restore --list "/backup/$partial"
    if ($LASTEXITCODE -ne 0) { throw "pg_restore --list failed on $partial (exit $LASTEXITCODE)" }
    $tableData = @($entries | Where-Object { $_ -match ' TABLE DATA ' }).Count

    Rename-Item -LiteralPath (Join-Path $BackupDir $partial) -NewName $name
    $sizeMB = [math]::Round((Get-Item -LiteralPath (Join-Path $BackupDir $name)).Length / 1MB, 1)

    # Retention: newest $Keep dumps survive; stale partials from crashed runs go too.
    Get-ChildItem -LiteralPath $BackupDir -Filter 'skillradar-*.dump' |
        Sort-Object Name -Descending | Select-Object -Skip $Keep |
        ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force; Write-Log "pruned $($_.Name)" }
    Get-ChildItem -LiteralPath $BackupDir -Filter '*.partial' |
        Where-Object { $_.LastWriteTime -lt (Get-Date).AddHours(-12) } |
        ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force; Write-Log "removed stale $($_.Name)" }

    $secs = [math]::Round(((Get-Date) - $started).TotalSeconds)
    Write-Log "OK $name ($sizeMB MB, $tableData tables with data, ${secs}s)"
    exit 0
}
catch {
    Write-Log "FAILED: $($_.Exception.Message)"
    exit 1
}
