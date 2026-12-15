$exe = "D:\Agent\BaseSwitch\.tools\rust\target\release\baseswitch-desktop.exe"
$log = "$env:APPDATA\baseswitch\backend.log"
$before = (Get-Content $log -Encoding UTF8 | Measure-Object -Line).Lines
$p = Start-Process $exe -PassThru
Start-Sleep -Seconds 12
Write-Output "== new log lines =="
$newLines = Get-Content $log -Encoding UTF8 | Select-Object -Skip $before
$newLines | ForEach-Object { Write-Output $_ }
Write-Output "== process state =="
$side = Get-Process -Name 'baseswitch' -ErrorAction SilentlyContinue
if ($side) { Write-Output ("sidecar running PID=" + ($side.Id -join ',')) } else { Write-Output "sidecar NOT running" }
$tail = ($newLines | Out-String)
if ($tail -match [regex]'api\] [\u4e00-\u9fff]+ :(\d+)') {
  $port = $Matches[1]
  Write-Output ("API port: " + $port)
  try {
    $r = Invoke-WebRequest -Uri "http://127.0.0.1:$port/api/providers" -UseBasicParsing -TimeoutSec 5
    Write-Output ("providers HTTP " + $r.StatusCode + " bytes " + $r.Content.Length)
  } catch { Write-Output ("API probe failed: " + $_.Exception.Message) }
}
Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
if ($side) { $side | Stop-Process -Force -ErrorAction SilentlyContinue }
Write-Output "cleanup done"
