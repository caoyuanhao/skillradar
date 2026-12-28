<#
.SYNOPSIS
  Register (or remove) the Windows scheduled task that runs watchdog.ps1 every
  30 minutes.

.DESCRIPTION
  Runs as the current user while logged on; does not wake the computer. The
  first run opens a window saying that the watchdog is on.

.EXAMPLE
  scripts\register-watchdog-task.ps1
  scripts\register-watchdog-task.ps1 -Remove
#>
[CmdletBinding()]
param([string]$TaskName = 'SkillRadar Watchdog', [switch]$Remove)
$ErrorActionPreference = 'Stop'

if ($Remove) {
    Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false
    Write-Host "Removed scheduled task '$TaskName'."
    exit 0
}

$script = Join-Path $PSScriptRoot 'watchdog.ps1'
# conhost --headless: powershell.exe on its own flashes a console window at
# every start, even with -WindowStyle Hidden.
$action = New-ScheduledTaskAction -Execute 'conhost.exe' `
    -Argument "--headless powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$script`""
# The interval is also the default of Step-Watchdog in watchdog-lib.ps1.
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 30)
$settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -ExecutionTimeLimit (New-TimeSpan -Minutes 5) `
    -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew
$principal = New-ScheduledTaskPrincipal -UserId "$env:USERDOMAIN\$env:USERNAME" -LogonType Interactive -RunLevel Limited

Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Settings $settings -Principal $principal `
    -Description "Reports SkillRadar problems (collection, containers, trends, backups). Script: $script" -Force | Out-Null
Write-Host "Registered '$TaskName': every 30 minutes. Running it once now to verify..."

# conhost always reports success, so look for what a completed check leaves.
$state = Join-Path $env:LOCALAPPDATA 'SkillRadar\watchdog.json'
$before = Get-Date
Start-ScheduledTask -TaskName $TaskName
do { Start-Sleep -Seconds 1 } until (((Test-Path $state) -and (Get-Item $state).LastWriteTime -ge $before) -or (Get-Date) -gt $before.AddMinutes(2))
if ((Test-Path $state) -and (Get-Item $state).LastWriteTime -ge $before) { Write-Host 'The check completed.' }
else { Write-Host "The check did not complete; see $env:LOCALAPPDATA\SkillRadar\watchdog.log"; exit 1 }
