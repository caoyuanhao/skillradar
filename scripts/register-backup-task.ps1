<#
.SYNOPSIS
  Register (or remove) a daily Windows scheduled task that runs backup-db.ps1.

.DESCRIPTION
  Runs as the current user, only while logged on (Docker Desktop needs the
  user session anyway), daily at -At. If the PC is asleep or off at that time,
  the task runs as soon as it is available again.

.EXAMPLE
  scripts\register-backup-task.ps1              # register, then run once to test
  scripts\register-backup-task.ps1 -At 1:00am
  scripts\register-backup-task.ps1 -Remove      # unregister
#>
[CmdletBinding()]
param(
    [string]$At = '3:30am',
    [string]$TaskName = 'SkillRadar DB Backup',
    [switch]$Remove,
    [switch]$NoTestRun
)
$ErrorActionPreference = 'Stop'

if ($Remove) {
    Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false
    Write-Host "Removed scheduled task '$TaskName'."
    exit 0
}

$script = Join-Path $PSScriptRoot 'backup-db.ps1'
$action = New-ScheduledTaskAction -Execute 'powershell.exe' `
    -Argument "-NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -File `"$script`""
$trigger = New-ScheduledTaskTrigger -Daily -At $At
$settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -ExecutionTimeLimit (New-TimeSpan -Hours 1) `
    -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew
$principal = New-ScheduledTaskPrincipal -UserId "$env:USERDOMAIN\$env:USERNAME" -LogonType Interactive -RunLevel Limited

Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Settings $settings -Principal $principal `
    -Description "Daily pg_dump of the SkillRadar database (keeps 7). Script: $script" -Force | Out-Null
Write-Host "Registered '$TaskName': daily at $At. Next run: $((Get-ScheduledTaskInfo -TaskName $TaskName).NextRunTime)"

if (-not $NoTestRun) {
    Write-Host 'Running it once now to verify...'
    Start-ScheduledTask -TaskName $TaskName
    $deadline = (Get-Date).AddMinutes(10)
    do { Start-Sleep -Seconds 10 } while ((Get-ScheduledTask -TaskName $TaskName).State -eq 'Running' -and (Get-Date) -lt $deadline)
    $code = (Get-ScheduledTaskInfo -TaskName $TaskName).LastTaskResult
    Write-Host ("Test run result: {0} ({1})" -f $code, $(if ($code -eq 0) { 'success' } else { 'failed - see backup.log' }))
}
