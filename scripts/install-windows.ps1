param([string]$BinDir = $PSScriptRoot)
$ErrorActionPreference = 'Stop'
$App = Join-Path $env:LOCALAPPDATA 'TCTAutoAuth'
$Task = 'TCTAutoAuthGo'
$Cli = Join-Path $App 'tct-autoauth.exe'
$Runner = Join-Path $App 'tct-autoauth-run.exe'
foreach ($name in @('tct-autoauth.exe','tct-autoauth-run.exe')) {
    if (-not (Test-Path -LiteralPath (Join-Path $BinDir $name) -PathType Leaf)) { throw "Missing $name" }
}
$existing = Get-ScheduledTask -TaskName $Task -ErrorAction SilentlyContinue
if ($existing) { Stop-ScheduledTask -TaskName $Task -ErrorAction SilentlyContinue }
New-Item -ItemType Directory -Force -Path $App | Out-Null
foreach ($name in @('tct-autoauth.exe','tct-autoauth-run.exe')) {
    $from = Join-Path $BinDir $name; $to = Join-Path $App $name
    if ([IO.Path]::GetFullPath($from) -ne [IO.Path]::GetFullPath($to)) { Copy-Item -LiteralPath $from -Destination $to -Force }
}
$uninstall = Join-Path $PSScriptRoot 'uninstall-windows.ps1'
if ((Test-Path -LiteralPath $uninstall) -and ([IO.Path]::GetFullPath($uninstall) -ne (Join-Path $App 'uninstall-windows.ps1'))) { Copy-Item -LiteralPath $uninstall -Destination $App -Force }
if (-not (Test-Path -LiteralPath (Join-Path $App 'config.json'))) { & $Cli configure; if ($LASTEXITCODE -ne 0) { throw 'Configuration failed.' } }
$sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$exe = [Security.SecurityElement]::Escape($Runner)
$xml = @"
<Task version="1.4" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>TCT Go captive portal authentication</Description></RegistrationInfo>
  <Triggers>
    <LogonTrigger><Enabled>true</Enabled><UserId>$sid</UserId><Delay>PT5S</Delay></LogonTrigger>
    <EventTrigger><Enabled>true</Enabled><Subscription>&lt;QueryList&gt;&lt;Query Id="0" Path="Microsoft-Windows-NetworkProfile/Operational"&gt;&lt;Select Path="Microsoft-Windows-NetworkProfile/Operational"&gt;*[System[Provider[@Name='Microsoft-Windows-NetworkProfile'] and EventID=10000]]&lt;/Select&gt;&lt;/Query&gt;&lt;/QueryList&gt;</Subscription><Delay>PT3S</Delay></EventTrigger>
    <EventTrigger><Enabled>true</Enabled><Subscription>&lt;QueryList&gt;&lt;Query Id="0" Path="System"&gt;&lt;Select Path="System"&gt;*[System[Provider[@Name='Microsoft-Windows-Power-Troubleshooter'] and EventID=1]]&lt;/Select&gt;&lt;/Query&gt;&lt;/QueryList&gt;</Subscription><Delay>PT3S</Delay></EventTrigger>
  </Triggers>
  <Principals><Principal id="User"><UserId>$sid</UserId><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>
  <Settings><MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy><DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries><StopIfGoingOnBatteries>false</StopIfGoingOnBatteries><StartWhenAvailable>true</StartWhenAvailable><ExecutionTimeLimit>PT1M</ExecutionTimeLimit><Enabled>true</Enabled></Settings>
  <Actions Context="User"><Exec><Command>$exe</Command><Arguments>run</Arguments></Exec></Actions>
</Task>
"@
Register-ScheduledTask -TaskName $Task -Xml $xml -Force | Out-Null
Start-ScheduledTask -TaskName $Task
Write-Host "Installed: $App"
