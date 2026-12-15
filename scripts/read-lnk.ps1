param([string]$Lnk)
$s = (New-Object -ComObject WScript.Shell).CreateShortcut($Lnk)
Write-Output ("Target: " + $s.TargetPath)
Write-Output ("WorkDir: " + $s.WorkingDirectory)
