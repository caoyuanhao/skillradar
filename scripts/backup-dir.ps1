# Shared by backup-db.ps1 and restore-db.ps1: picks the backup folder.
function Resolve-BackupDir([string]$Given) {
    if ($Given) { return $Given }
    if ($env:SKILLRADAR_BACKUP_DIR) { return $env:SKILLRADAR_BACKUP_DIR }
    $local = Join-Path $PSScriptRoot 'backup-dir.local'
    if (Test-Path -LiteralPath $local) {
        $line = (Get-Content -LiteralPath $local -TotalCount 1).Trim()
        if ($line) { return $line }
    }
    return Join-Path (Split-Path $PSScriptRoot -Parent | Split-Path -Parent) 'skillradar-backups'
}
