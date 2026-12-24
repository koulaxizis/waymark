# Smoke tests of the portable Windows build, for .github/workflows/smoke.yml.
#
#   A  The exe starts: once as the runner's own account from a folder it may
#      write, once as a new local Standard user. It passes when the exe is
#      still running after 20 s and WebView2 has made its folder.
#   B  As the Standard user the exe sits in a folder that account may only
#      read: settings go to %APPDATA%\Waymark, the Agent folder to
#      %USERPROFILE%\Waymark, nothing is written next to the exe
#      (TestReadOnlyFolder, and the window start above).
#   C  Agent and Controller pair as two processes, as the Standard user
#      (TestTwoProcesses).
#
# The Standard user's password is random, masked and lives only for this
# run; the account is removed at the end. Screenshots and logs go to -Out.
param(
  [Parameter(Mandatory)] [string] $Exe,       # WaymarkRemote.exe
  [Parameter(Mandatory)] [string] $AppTest,   # go test -c of ./cmd/waymark-remote
  [Parameter(Mandatory)] [string] $CtrlTest,  # go test -c of ./internal/controller
  [Parameter(Mandatory)] [string] $Out
)
$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force $Out | Out-Null
$results = [ordered]@{}
$failed = $false

function Shot([string] $name) {
  try {
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    $b = [Windows.Forms.SystemInformation]::VirtualScreen
    $bmp = New-Object Drawing.Bitmap $b.Width, $b.Height
    $g = [Drawing.Graphics]::FromImage($bmp)
    $g.CopyFromScreen($b.Left, $b.Top, 0, 0, $bmp.Size)
    $bmp.Save((Join-Path $Out "$name.png"), [Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose(); $bmp.Dispose()
  } catch { Write-Output "screenshot $name failed: $($_.Exception.Message)" }
}

# Waits for WebView2's folder and checks the process is still there 20 s
# after the start. Returns "" on success, else what went wrong.
function Watch-Start($proc, [string] $webview, [string] $name) {
  $t0 = Get-Date
  $seen = $false
  while (((Get-Date) - $t0).TotalSeconds -lt 60) {
    if (Test-Path (Join-Path $webview 'EBWebView')) { $seen = $true }
    if ($seen -and ((Get-Date) - $t0).TotalSeconds -ge 20) { break }
    if ($proc.HasExited) { break }
    Start-Sleep -Milliseconds 500
  }
  Shot $name
  $proc.Refresh()
  if ($proc.HasExited) { return "the exe ended after $([int]((Get-Date) - $t0).TotalSeconds) s, exit code $($proc.ExitCode)" }
  if (-not $seen) { return "WebView2 made no folder in $webview within 60 s" }
  return ''
}

function Stop-Tree([int] $id) {
  & taskkill.exe /PID $id /T /F 2>&1 | Out-Null
}

$session = (Get-Process -Id $PID).SessionId
Write-Output "runner session $session, interactive=$([Environment]::UserInteractive)"

# ---- A, runner account, writable folder ------------------------------------
$rw = 'C:\wms\rw'
New-Item -ItemType Directory -Force $rw | Out-Null
Copy-Item $Exe "$rw\WaymarkRemote.exe"
if ($session -eq 0) {
  $results['A  start, runner account'] = 'skipped: the runner has no desktop (session 0)'
} else {
  $p = Start-Process "$rw\WaymarkRemote.exe" -WorkingDirectory $rw -PassThru
  $why = Watch-Start $p "$rw\Waymark data\webview" 'A-runner-account'
  if (-not $p.HasExited) { Stop-Tree $p.Id }
  if ($why) { $results['A  start, runner account'] = "FAIL: $why"; $failed = $true }
  else { $results['A  start, runner account'] = 'ok: running after 20 s, WebView2 folder next to the exe' }
}

# ---- the Standard user and the read-only folder ------------------------------
$ro = 'C:\wms\ro'
$so = 'C:\wms\out'
New-Item -ItemType Directory -Force $ro, $so | Out-Null
Copy-Item $Exe "$ro\WaymarkRemote.exe"
Copy-Item $AppTest "$ro\app.test.exe"
Copy-Item $CtrlTest "$ro\controller.test.exe"

$b = New-Object byte[] 24
[Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
$pw = [Convert]::ToBase64String($b) + 'aA1!'
Write-Output "::add-mask::$pw"
$sec = ConvertTo-SecureString $pw -AsPlainText -Force
New-LocalUser -Name wmstd -Password $sec -PasswordNeverExpires | Out-Null
Add-LocalGroupMember -Group Users -Member wmstd
$cred = New-Object System.Management.Automation.PSCredential('wmstd', $sec)
try {
  # Only read and run for the Standard user: no inherited "Authenticated
  # Users: Modify" from C:\.
  & icacls.exe $ro /inheritance:r /grant:r 'Administrators:(OI)(CI)F' 'SYSTEM:(OI)(CI)F' 'wmstd:(OI)(CI)RX' | Out-Null
  & icacls.exe $so /grant 'wmstd:(OI)(CI)M' | Out-Null
  $before = (Get-ChildItem -Force $ro | ForEach-Object Name | Sort-Object) -join '|'

  # Start-Process -Credential passes on the runner's environment: the
  # helper points the profile folders at the Standard user's own first.
  @'
param([string] $Mode)
$o = 'C:\wms\out'
$prof = [Environment]::GetFolderPath('UserProfile')
$env:USERPROFILE = $prof; $env:HOMEDRIVE = $prof.Substring(0, 2); $env:HOMEPATH = $prof.Substring(2)
$env:USERNAME = 'wmstd'; $env:APPDATA = "$prof\AppData\Roaming"; $env:LOCALAPPDATA = "$prof\AppData\Local"
$env:TEMP = "$prof\AppData\Local\Temp"; $env:TMP = $env:TEMP
New-Item -ItemType Directory -Force $env:TEMP, $env:APPDATA | Out-Null
if ($Mode -eq 'gui') {
  $p = Start-Process 'C:\wms\ro\WaymarkRemote.exe' -WorkingDirectory 'C:\wms\ro' -PassThru
  "$($p.Id)" | Set-Content "$o\gui.pid"
  "$env:APPDATA" | Set-Content "$o\gui.appdata"
  exit 0
}
$w = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
"admin=$($w.IsInRole('Administrators')) user=$($w.Identity.Name)" | Set-Content "$o\who.txt"
Push-Location $env:TEMP
$env:WM_SMOKE_READONLY = '1'
& C:\wms\ro\app.test.exe '-test.run=^TestReadOnlyFolder$' '-test.v' '-test.count=1' > "$o\B-readonly.txt" 2>&1
"B exit=$LASTEXITCODE" | Set-Content "$o\std-summary.txt"
Remove-Item Env:\WM_SMOKE_READONLY
& C:\wms\ro\controller.test.exe '-test.run=^TestTwoProcesses$' '-test.v' '-test.count=1' > "$o\C-two-processes.txt" 2>&1
"C exit=$LASTEXITCODE" | Add-Content "$o\std-summary.txt"
Pop-Location
'@ | Set-Content -Encoding utf8 "$so\std.ps1"

  # ---- B and C, as the Standard user ----------------------------------------
  $pr = Start-Process powershell.exe -ArgumentList '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "$so\std.ps1", 'tests' `
    -Credential $cred -LoadUserProfile -WorkingDirectory $so -PassThru -WindowStyle Hidden
  if (-not $pr.WaitForExit(600000)) { Stop-Tree $pr.Id; throw 'the Standard user tests timed out' }
  $who = Get-Content "$so\who.txt"
  Write-Output $who
  if ($who -match 'admin=True') { throw 'the tests ran with admin rights' }
  $sum = Get-Content "$so\std-summary.txt"
  foreach ($k in 'B', 'C') {
    $line = $sum | Where-Object { $_ -like "$k exit=*" }
    $file = if ($k -eq 'B') { "$so\B-readonly.txt" } else { "$so\C-two-processes.txt" }
    $log = Get-Content $file -Raw
    $label = if ($k -eq 'B') { 'B  read-only folder, Standard user' } else { 'C  pairing in two processes, Standard user' }
    if ($line -eq "$k exit=0" -and $log -match '--- PASS') {
      $detail = ($log -split "`n" | Where-Object { $_ -match 'readonly_test|twoproc_test' } | Select-Object -First 2) -join ' '
      $results[$label] = "ok $($detail.Trim())"
    } else {
      $results[$label] = "FAIL ($line)"; $failed = $true
      Write-Output "=== $label"; Write-Output $log
    }
  }

  # ---- A and B, the window as the Standard user -----------------------------
  if ($session -eq 0) {
    $results['A+B start, Standard user, read-only folder'] = 'skipped: the runner has no desktop (session 0)'
  } else {
    $h = Start-Process powershell.exe -ArgumentList '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "$so\std.ps1", 'gui' `
      -Credential $cred -LoadUserProfile -WorkingDirectory $so -PassThru -WindowStyle Hidden
    $h.WaitForExit(60000) | Out-Null
    if (-not (Test-Path "$so\gui.pid")) {
      $results['A+B start, Standard user, read-only folder'] = 'FAIL: the exe could not be started as the Standard user'; $failed = $true
    } else {
      $gp = Get-Process -Id ([int](Get-Content "$so\gui.pid")) -ErrorAction SilentlyContinue
      $appdata = (Get-Content "$so\gui.appdata").Trim()
      if (-not $gp) {
        $results['A+B start, Standard user, read-only folder'] = 'FAIL: the exe ended at once'; $failed = $true
        Shot 'A-standard-user'
      } else {
        $why = Watch-Start $gp "$appdata\Waymark\Waymark data\webview" 'A-standard-user'
        if (-not $gp.HasExited) { Stop-Tree $gp.Id }
        $after = (Get-ChildItem -Force $ro | ForEach-Object Name | Sort-Object) -join '|'
        if (-not $why -and $after -ne $before) { $why = "something was written next to the exe: $after" }
        if ($why) { $results['A+B start, Standard user, read-only folder'] = "FAIL: $why"; $failed = $true }
        else { $results['A+B start, Standard user, read-only folder'] = 'ok: running after 20 s, WebView2 folder in %APPDATA%\Waymark, nothing next to the exe' }
      }
    }
  }
} finally {
  Get-Process -Name WaymarkRemote -ErrorAction SilentlyContinue | ForEach-Object { Stop-Tree $_.Id }
  Start-Sleep -Seconds 2
  Remove-LocalUser wmstd -ErrorAction SilentlyContinue
  Copy-Item "$so\*.txt" $Out -ErrorAction SilentlyContinue
}

$table = "| Check | Result |`n| --- | --- |`n" + (($results.GetEnumerator() | ForEach-Object { "| $($_.Key) | $($_.Value) |" }) -join "`n")
Write-Output $table
if ($env:GITHUB_STEP_SUMMARY) { "## Windows smoke tests`n`n$table`n" | Add-Content $env:GITHUB_STEP_SUMMARY }
if ($failed) { exit 1 }
exit 0
