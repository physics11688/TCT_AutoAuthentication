$ErrorActionPreference = 'Stop'
$Task = 'TCTAutoAuthGo'
$App = Join-Path $env:LOCALAPPDATA 'TCTAutoAuth'
$Cli = Join-Path $App 'tct-autoauth.exe'
if (Get-ScheduledTask -TaskName $Task -ErrorAction SilentlyContinue) {
    Stop-ScheduledTask -TaskName $Task -ErrorAction SilentlyContinue
    Unregister-ScheduledTask -TaskName $Task -Confirm:$false
}
if (Test-Path -LiteralPath $Cli) { & $Cli forget; if ($LASTEXITCODE -ne 0) { throw 'Credential removal failed.' } }
foreach ($name in @('tct-autoauth.exe','tct-autoauth-run.exe','uninstall-windows.ps1')) {
    $path = Join-Path $App $name; if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Force }
}
if ((Test-Path -LiteralPath $App) -and -not (Get-ChildItem -LiteralPath $App -Force)) { Remove-Item -LiteralPath $App }
