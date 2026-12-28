<#
.SYNOPSIS
  The window of watchdog.ps1: bottom right, on top, takes no focus, stays
  until it is closed.

.DESCRIPTION
  Not a Windows notification: those vanish without a trace when the user has
  notifications turned off, and an unseen alert is no alert.
#>
[CmdletBinding()]
param([Parameter(Mandatory)][string]$File) # JSON list of { title, detail, action }

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName PresentationFramework
$window = [Windows.Markup.XamlReader]::Parse(@'
<Window xmlns="http://schemas.microsoft.com/winfx/2006/xaml/presentation" xmlns:x="http://schemas.microsoft.com/winfx/2006/xaml"
        Title="SkillRadar" Width="420" SizeToContent="Height" MaxHeight="640" WindowStyle="None" ResizeMode="NoResize"
        AllowsTransparency="True" Background="Transparent" Topmost="True" ShowActivated="False" ShowInTaskbar="False">
  <Border Margin="12" Padding="18,14,18,16" Background="White" BorderBrush="#D0D5DD" BorderThickness="1" CornerRadius="8"
          TextElement.FontFamily="Segoe UI" TextElement.FontSize="13" TextElement.Foreground="#344054">
    <Border.Effect><DropShadowEffect BlurRadius="14" ShadowDepth="2" Opacity="0.25"/></Border.Effect>
    <DockPanel>
      <TextBlock x:Name="Header" DockPanel.Dock="Top" FontSize="12" Foreground="#667085"/>
      <StackPanel DockPanel.Dock="Bottom" Orientation="Horizontal" HorizontalAlignment="Right" Margin="0,16,0,0">
        <Button x:Name="Docker" Content="Start Docker" Padding="14,5" Margin="0,0,8,0" Visibility="Collapsed"/>
        <Button x:Name="Close" Content="Close" Padding="14,5"/>
      </StackPanel>
      <ScrollViewer VerticalScrollBarVisibility="Auto"><StackPanel x:Name="List" Margin="0,0,6,0"/></ScrollViewer>
    </DockPanel>
  </Border>
</Window>
'@)

function Add-Text([string]$Text, [string]$Color, [string]$Weight, [string]$Margin) {
    $t = New-Object Windows.Controls.TextBlock
    $t.Text = $Text; $t.TextWrapping = 'Wrap'; $t.Foreground = $Color; $t.FontWeight = $Weight; $t.Margin = $Margin
    $null = $window.FindName('List').Children.Add($t)
}
# The window can stay open for hours, so say when this was true.
$window.FindName('Header').Text = 'SkillRadar, ' + (Get-Date).ToString('d MMMM HH:mm', [Globalization.CultureInfo]::InvariantCulture)
$problems = Get-Content -LiteralPath $File -Raw -Encoding UTF8 | ConvertFrom-Json
foreach ($p in $problems) {
    Add-Text $p.title '#101828' 'SemiBold' '0,10,0,0'
    Add-Text $p.detail '#475467' 'Normal' '0,2,0,0'
    if ($p.action -eq 'start-docker') { $window.FindName('Docker').Visibility = 'Visible' }
}

$window.FindName('Close').Add_Click({ $window.Close() })
$window.FindName('Docker').Add_Click({
        Start-Process docker -ArgumentList 'desktop', 'start' -WindowStyle Hidden
        $window.Close()
    })
$window.Add_Loaded({
        $area = [Windows.SystemParameters]::WorkArea
        $window.Left = $area.Right - $window.ActualWidth
        $window.Top = $area.Bottom - $window.ActualHeight
    })
$null = $window.ShowDialog()
