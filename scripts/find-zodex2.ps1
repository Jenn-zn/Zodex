Write-Output "== HKLM uninstall =="
Get-ChildItem 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall' -ErrorAction SilentlyContinue | ForEach-Object {
  $p = Get-ItemProperty $_.PSPath
  if ($p.DisplayName -match 'odex|witch') {
    Write-Output ($p.DisplayName + ' | ' + $p.InstallLocation)
  }
}
Write-Output "== Search exe (depth-limited) =="
$roots = @(
  "$env:LOCALAPPDATA\Programs",
  "$env:LOCALAPPDATA",
  "$env:USERPROFILE\Desktop",
  "$env:USERPROFILE\Downloads",
  "C:\Program Files",
  "C:\Program Files (x86)"
)
foreach ($r in $roots) {
  if (Test-Path $r) {
    Get-ChildItem $r -Recurse -Depth 2 -Include 'Zodex.exe','Codex Switch.exe','baseswitch-desktop.exe' -File -ErrorAction SilentlyContinue |
      ForEach-Object { Write-Output $_.FullName }
  }
}
Write-Output "== Desktop shortcuts =="
Get-ChildItem "$env:USERPROFILE\Desktop","$env:PUBLIC\Desktop" -Filter '*.lnk' -ErrorAction SilentlyContinue | ForEach-Object {
  $sh = New-Object -ComObject WScript.Shell
  $lnk = $sh.CreateShortcut($_.FullName)
  if ($lnk.TargetPath -match 'odex|witch|baseswitch') {
    Write-Output ($_.Name + ' -> ' + $lnk.TargetPath)
  }
}
