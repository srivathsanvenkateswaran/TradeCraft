<#
Installs, upgrades and uninstalls the MSI on a Windows runner, with TradeCraft running and without:

    install-test.ps1 -Msi <0.1.0-rc.1> -Msi2 <0.1.0> -Older <0.0.9> -Release <msi> -ReleaseVersion <v> `
        -BundleId <id> -Logs <folder>

-Msi and -Msi2 are two builds of one commit whose versions are the same to Windows Installer, -Older is an
MSI with a lower one, and -Release is the file that goes into the release. It installs into the profile of
the user who runs it, so it runs on GitHub's runners only.
#>
param(
    [Parameter(Mandatory)][string]$Msi,
    [Parameter(Mandatory)][string]$Msi2,
    [Parameter(Mandatory)][string]$Older,
    [Parameter(Mandatory)][string]$Release,
    [Parameter(Mandatory)][string]$ReleaseVersion,
    [Parameter(Mandatory)][string]$BundleId,
    [Parameter(Mandatory)][string]$Logs
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

foreach ($f in $Msi, $Msi2, $Older, $Release) {
    if (-not (Test-Path -PathType Leaf $f)) { throw "install-test.ps1: $f is not there" }
}
# msiexec takes a / inside a path for the start of a switch.
$Msi, $Msi2, $Older, $Release = $Msi, $Msi2, $Older, $Release | ForEach-Object { (Resolve-Path $_).Path }
if ($env:GITHUB_ACTIONS -ne 'true') { throw 'install-test.ps1: it installs and removes TradeCraft for this user, and runs on GitHub Actions only' }

$folder = Join-Path $env:LOCALAPPDATA 'Programs\TradeCraft'
$exe = Join-Path $folder 'tradecraft.exe'
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'TradeCraft.lnk'
$dataFolder = Join-Path $env:APPDATA 'TradeCraft\data'
$marker = Join-Path $dataFolder 'marker.txt'
New-Item -ItemType Directory -Force $Logs | Out-Null

Add-Type -Namespace TradeCraft -Name Windows -MemberDefinition @'
public delegate bool Each(System.IntPtr hwnd, System.IntPtr param);
[System.Runtime.InteropServices.DllImport("user32.dll")] static extern bool EnumWindows(Each each, System.IntPtr param);
[System.Runtime.InteropServices.DllImport("user32.dll")] static extern bool IsWindowVisible(System.IntPtr hwnd);
[System.Runtime.InteropServices.DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(System.IntPtr hwnd, out uint pid);
public static int Visible(uint pid) {
    int n = 0;
    EnumWindows((hwnd, p) => { uint owner; GetWindowThreadProcessId(hwnd, out owner); if (owner == pid && IsWindowVisible(hwnd)) n++; return true; }, System.IntPtr.Zero);
    return n;
}
'@

function Assert([bool]$ok, [string]$what) {
    if (-not $ok) { throw "FAILED: $what" }
    Write-Host "ok: $what"
}

# Runs msiexec and returns its exit code. A dialog that waits for an answer would hang a silent upgrade, so
# it has three minutes.
function Invoke-Msi([string]$what, [string]$arguments) {
    $log = Join-Path $Logs "$what.log"
    $p = Start-Process msiexec.exe -PassThru -ArgumentList "$arguments /l*v `"$log`""
    $null = $p.Handle # else ExitCode is empty
    if (-not $p.WaitForExit(180000)) {
        $p.Kill()
        throw "FAILED: $what has not ended in three minutes; see $log"
    }
    Write-Host "$what ended with $($p.ExitCode)"
    $p.ExitCode
}

function Get-Entries {
    @(Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*' -ErrorAction Ignore |
        Where-Object { $_.PSObject.Properties['DisplayName'] -and $_.DisplayName -eq 'TradeCraft' })
}

function Assert-Installed([string]$version) {
    $said = (& $exe -version | Out-String).Trim()
    Assert ($said -match "(^|\s)$([regex]::Escape($version))(\s|$)") "the installed exe says it is ${version}: $said"
    Assert (Test-Path $shortcut) 'the Start menu has the shortcut'
    $link = (New-Object -ComObject Shell.Application).Namespace((Split-Path $shortcut)).ParseName((Split-Path -Leaf $shortcut))
    Assert ($link.ExtendedProperty('System.AppUserModel.ID') -eq $BundleId) "the shortcut's AppUserModelID is $BundleId"
    $entries = Get-Entries
    Assert ($entries.Count -eq 1) 'there is one uninstall entry, under HKCU'
    Assert ($entries[0].Publisher -eq 'TradeCraft contributors') 'its publisher is TradeCraft contributors'
    Assert ($entries[0].InstallLocation.TrimEnd('\') -eq $folder) "its InstallLocation is $folder"
    foreach ($f in 'LICENSE-MIT', 'LICENSE-APACHE', 'NOTICE', 'THIRD_PARTY_NOTICES.txt') {
        Assert (Test-Path (Join-Path $folder $f)) "$f is installed"
    }
    Assert (-not (Test-Path (Join-Path $folder 'portable.txt'))) 'the installed copy is not portable'
}

# Starts the installed app on a home of its own with two windows, one of them with a layout whose changes
# are not saved. Such a window refuses an ordinary close and asks.
function Start-App([string]$name) {
    $appHome = Join-Path ([IO.Path]::GetTempPath()) "tradecraft-$name-$PID"
    $data = New-Item -ItemType Directory -Force (Join-Path $appHome 'data')
    Set-Content -NoNewline (Join-Path $data 'state.json') @'
{"settings":{"autosave":false},"layoutId":"A","layouts":{
"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"opened":9},
"B":{"name":"Beta","layout":"s","panes":[{"symbol":"BINANCE:ETHUSDT","tf":"1h"}],"active":0,"opened":5,
"draft":{"layout":"s","panes":[{"symbol":"BINANCE:SOLUSDT","tf":"1h"}],"active":0}}}}
'@
    Set-Content -NoNewline (Join-Path $data 'desktop.json') @'
{"windows":[{"frame":[40,40,700,500],"mode":"windowed","tabs":[{"layout":"A"}],"active":0},
{"frame":[120,120,700,500],"mode":"windowed","tabs":[{"layout":"B"}],"active":0}]}
'@
    $p = Start-Process $exe -PassThru -ArgumentList "-home `"$appHome`" -port 0" `
        -RedirectStandardError (Join-Path $Logs "app-$name.log") -RedirectStandardOutput (Join-Path $Logs "app-$name.out.log")
    $null = $p.Handle
    $deadline = (Get-Date).AddSeconds(60)
    while ([TradeCraft.Windows]::Visible($p.Id) -lt 2 -or -not (Test-Path (Join-Path $data 'tradecraft-app.json'))) {
        if ($p.HasExited -or (Get-Date) -gt $deadline) {
            Get-Content (Join-Path $Logs "app-$name.log") | Out-Host
            throw "FAILED: TradeCraft does not show its two windows (has it exited: $($p.HasExited))"
        }
        Start-Sleep -Milliseconds 250
    }
    Start-Sleep -Seconds 2 # some frames
    Write-Host "TradeCraft runs as $($p.Id) with two windows, one with unsaved changes"
    @{ Process = $p; Data = $data.FullName; Name = $name }
}

# The app stopped by itself, in order: exit code 0, its lock file's twin gone, the draft and both windows
# kept. A process that was ended from outside has another exit code and leaves tradecraft-app.json behind.
function Assert-Stopped($app) {
    Assert ($app.Process.WaitForExit(15000)) 'the running TradeCraft was closed'
    Get-Content (Join-Path $Logs "app-$($app.Name).log") | Out-Host
    Assert ($app.Process.ExitCode -eq 0) "it stopped by itself (exit code $($app.Process.ExitCode))"
    Assert (-not (Test-Path (Join-Path $app.Data 'tradecraft-app.json'))) 'it freed its data folder'
    $state = Get-Content -Raw (Join-Path $app.Data 'state.json') | ConvertFrom-Json
    Assert ($state.layouts.B.draft.panes[0].symbol -eq 'BINANCE:SOLUSDT') 'the unsaved layout is still there as a draft'
    Assert ($state.layouts.B.panes[0].symbol -eq 'BINANCE:ETHUSDT') 'the draft was not saved over the layout'
    $prefs = Get-Content -Raw (Join-Path $app.Data 'desktop.json') | ConvertFrom-Json
    Assert (@($prefs.windows).Count -eq 2) 'both windows come back at the next launch'
}

Write-Host '--- The package asks for no administrator'
$installer = New-Object -ComObject WindowsInstaller.Installer
foreach ($f in $Msi, $Msi2, $Release) {
    # Property 15 is the word count; its bit 8 says that no elevated privileges are needed.
    Assert (($installer.SummaryInformation($f, 0).Property(15) -band 8) -ne 0) "$(Split-Path -Leaf $f) is marked as needing no elevation"
}
# The packages stay open until these objects are collected.
$installer = $null
[GC]::Collect()
[GC]::WaitForPendingFinalizers()

Write-Host '--- A first install, of the release candidate'
Assert ((Invoke-Msi 'install-rc' "/i `"$Msi`" /qn") -eq 0) 'the install succeeds'
Assert-Installed '0.1.0-rc.1'
New-Item -ItemType Directory -Force $dataFolder | Out-Null
Set-Content -NoNewline $marker 'keep me'

Write-Host '--- The final release over the candidate, silently, while TradeCraft runs'
$app = Start-App 'upgrade-silent'
# 3010 would mean that files in use are replaced at the next restart.
Assert ((Invoke-Msi 'upgrade-silent' "/i `"$Msi2`" /qn /norestart") -eq 0) 'the upgrade succeeds and asks for no restart'
Assert-Stopped $app
Assert-Installed '0.1.0'

Write-Host '--- An older version is refused'
Assert ((Invoke-Msi 'downgrade' "/i `"$Older`" /qn") -eq 1603) 'an older MSI is refused'
Assert-Installed '0.1.0'

Write-Host '--- An upgrade with /passive, as the ArtCraft launcher runs it, while TradeCraft runs'
$app = Start-App 'upgrade-passive'
Assert ((Invoke-Msi 'upgrade-passive' "/i `"$Msi`" /passive /norestart") -eq 0) 'the upgrade succeeds and asks for no restart'
Assert-Stopped $app
Assert-Installed '0.1.0-rc.1'

Write-Host '--- An uninstall while TradeCraft runs'
$app = Start-App 'uninstall'
Assert ((Invoke-Msi 'uninstall' "/x `"$Msi`" /qn /norestart") -eq 0) 'the uninstall succeeds and asks for no restart'
Assert-Stopped $app
function Assert-Gone {
    Assert (-not (Test-Path $folder)) 'the program folder is gone'
    Assert (-not (Test-Path $shortcut)) 'the shortcut is gone'
    Assert ((Get-Entries).Count -eq 0) 'the uninstall entry is gone'
    Assert (-not (Test-Path 'HKCU:\Software\TradeCraft')) 'the registry key is gone'
    Assert ((Get-Content -Raw $marker) -eq 'keep me') 'the data folder is as it was'
}
Assert-Gone

Write-Host "--- The release's own MSI, $ReleaseVersion"
Assert ((Invoke-Msi 'install-release' "/i `"$Release`" /qn") -eq 0) 'the install succeeds'
Assert-Installed $ReleaseVersion
Assert ((Invoke-Msi 'uninstall-release' "/x `"$Release`" /qn") -eq 0) 'the uninstall succeeds'
Assert-Gone
Write-Host 'The install tests passed.'
