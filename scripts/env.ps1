# 本机构建环境（PowerShell 版）：. .\scripts\env.ps1
# 用法：在 PowerShell 里执行  . .\scripts\env.ps1  （注意前面的点）
$root = Split-Path $PSScriptRoot -Parent

$env:RUSTUP_HOME = "$root\.tools\rust\rustup"
$env:CARGO_HOME = "$root\.tools\rust\cargo"
$env:CARGO_TARGET_DIR = "$root\.tools\rust\target"
$env:GOPATH = "$root\.tools\gopath"
$env:GOCACHE = "$root\.tools\gocache"

$sc = Get-ChildItem "$root\.tools\rust\rustup\toolchains\*\lib\rustlib\x86_64-pc-windows-gnu\bin\self-contained" -ErrorAction SilentlyContinue | Select-Object -First 1
$env:PATH = "C:\Program Files\nodejs;$root\.tools\go\bin;$root\.tools\rust\cargo\bin;$root\.tools\rust\mingw\mingw64\bin;$($sc.FullName);$env:PATH"

Write-Host "环境就绪: go $(go version 2>$null | Select-String 'go\d+\.\d+' )"
