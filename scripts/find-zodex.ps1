Write-Output "== Uninstall entries =="
Get-ChildItem 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall' -ErrorAction SilentlyContinue | ForEach-Object {
  $p = Get-ItemProperty $_.PSPath
  if ($p.DisplayName -match 'odex|witch|baseswitch') {
    Write-Output ($p.DisplayName + ' | ' + $p.InstallLocation + ' | ' + $p.UninstallString)
  }
}
Write-Output "== Program dirs =="
$paths = @("$env:LOCALAPPDATA\Programs", "$env:LOCALAPPDATA", "C:\Program Files", "C:\Program Files (x86)")
foreach ($base in $paths) {
  Get-ChildItem $base -Directory -ErrorAction SilentlyContinue |
    Where-Object { $_.Name -match 'odex|witch|baseswitch' } |
    ForEach-Object { Write-Output $_.FullName }
}
Write-Output "== Zodex.exe on disk (quick spots) =="
$candidates = @(
  "$env:LOCALAPPDATA\Programs\Zodex\Zodex.exe",
  "$env:LOCALAPPDATA\Zodex\Zodex.exe",
  "C:\Program Files\Zodex\Zodex.exe"
)
foreach ($c in $candidates) { if (Test-Path $c) { Write-Output $c } }
