<#
Installs, upgrades and uninstalls the MSI on a Windows runner:

    install-test.ps1 -Msi <0.1.0-rc.1> -Msi2 <0.1.0> -Older <0.0.9> -Release <msi> -ReleaseVersion <v> `
        -BundleId <id> -Logs <folder> [-AppOpen] [-Result <file>]

-Msi and -Msi2 are two builds of one commit whose versions are the same to Windows Installer, -Older is an
MSI with a lower one, and -Release is the file that goes into the release. Without -AppOpen, TradeCraft is
closed throughout. With it, only the two upgrades and the uninstall of a TradeCraft that is open are tested.
<Result> says how it ended: passed, failed and why, or unfinished.

It installs into the profile of the user who runs it, so it runs on GitHub's runners only.
#>
param(
    [Parameter(Mandatory)][string]$Msi,
    [Parameter(Mandatory)][string]$Msi2,
    [Parameter(Mandatory)][string]$Older,
    [Parameter(Mandatory)][string]$Release,
    [Parameter(Mandatory)][string]$ReleaseVersion,
    [Parameter(Mandatory)][string]$BundleId,
    [Parameter(Mandatory)][string]$Logs,
    [switch]$AppOpen,
    [string]$Result
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# However the test ends, the TradeCraft it started doesn't outlive it: the job would wait for that process.
$script:running = $null
$script:failed = @()
trap {
    if ($Result) { Set-Content -Path $Result -Value "failed: $((@($script:failed) + "$_") -join '; ')" }
    if ($script:running -and -not $script:running.HasExited) { $script:running.Kill() }
    Write-Host "Stopped: $_"
    if ($script:failed) { Write-Host "Failed before that: $($script:failed -join '; ')" }
    break
}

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
if ($Result) {
    New-Item -ItemType Directory -Force (Split-Path $Result) | Out-Null
    Set-Content -Path $Result -Value 'unfinished'
}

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

Add-Type -Namespace TradeCraft -Name RestartManager -MemberDefinition @'
[StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)] public struct Info {
    public int Pid; public System.Runtime.InteropServices.ComTypes.FILETIME Start;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 256)] public string Name;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 64)] public string Service;
    public int Type; public uint Status; public uint Session; [MarshalAs(UnmanagedType.Bool)] public bool Restartable;
}
[DllImport("rstrtmgr.dll", CharSet = CharSet.Unicode)] static extern int RmStartSession(out uint session, int flags, System.Text.StringBuilder key);
[DllImport("rstrtmgr.dll")] static extern int RmEndSession(uint session);
[DllImport("rstrtmgr.dll", CharSet = CharSet.Unicode)] static extern int RmRegisterResources(uint session, uint files, string[] names, uint apps, System.IntPtr app, uint services, string[] service);
[DllImport("rstrtmgr.dll")] static extern int RmGetList(uint session, out uint needed, ref uint count, [In, Out] Info[] apps, ref uint reasons);
public static Info[] Users(string[] files) {
    uint session;
    int e = RmStartSession(out session, 0, new System.Text.StringBuilder(64));
    if (e != 0) throw new System.ComponentModel.Win32Exception(e);
    try {
        e = RmRegisterResources(session, (uint)files.Length, files, 0, System.IntPtr.Zero, 0, null);
        if (e != 0) throw new System.ComponentModel.Win32Exception(e);
        var apps = new Info[64];
        uint needed, count = 64, reasons = 0;
        e = RmGetList(session, out needed, ref count, apps, ref reasons);
        if (e != 0) throw new System.ComponentModel.Win32Exception(e);
        System.Array.Resize(ref apps, (int)count);
        return apps;
    } finally { RmEndSession(session); }
}
'@

# A failed check is noted and the test goes on, so that one run shows everything; it fails at the end.
function Assert([bool]$ok, [string]$what) {
    if ($ok) { Write-Host "ok: $what"; return }
    Write-Host "FAILED: $what"
    $script:failed += $what
}

# Waits until no program but TradeCraft has used the installed files for twenty seconds. GitHub's runner has a
# monitor (provjobd.exe) that now and then reads a program that has started, for a second or two. An msiexec in
# that moment has the Restart Manager close the monitor with TradeCraft, as a user of the same files, and the
# runner goes with it: the job hangs until its time limit and leaves no log.
function Wait-FilesUnused {
    if (-not (Test-Path $folder)) { return }
    $files = @(Get-ChildItem -File $folder | ForEach-Object FullName)
    $start = $last = Get-Date
    $seen = @{}
    while (((Get-Date) - $last).TotalSeconds -lt 20) {
        if (((Get-Date) - $start).TotalSeconds -gt 180) { throw "FAILED: other programs keep using the installed files: $($seen.Keys -join ', ')" }
        foreach ($u in [TradeCraft.RestartManager]::Users($files)) {
            if ($script:running -and $u.Pid -eq $script:running.Id) { continue }
            $last = Get-Date
            if (-not $seen[$u.Name]) { Write-Host ('{0} uses the installed files, {1:n1} s into the wait' -f $u.Name, ($last - $start).TotalSeconds) }
            $seen[$u.Name] = $true
        }
        Start-Sleep -Milliseconds 50
    }
}

# Runs msiexec and returns its exit code. A dialog that waits for an answer would hang a silent upgrade, so
# it has three minutes.
function Invoke-Msi([string]$what, [string]$arguments) {
    Wait-FilesUnused
    $log = Join-Path $Logs "$what.log"
    $p = Start-Process msiexec.exe -PassThru -ArgumentList "$arguments /l*v `"$log`""
    $null = $p.Handle # else ExitCode is empty
    if (-not $p.WaitForExit(180000)) {
        Get-Content -Tail 25 $log | Write-Host
        $p.Kill()
        throw "FAILED: $what has not ended in three minutes; the end of its log is above"
    }
    Write-Host "$what ended with $($p.ExitCode)"
    $p.ExitCode
}

# TradeCraft's uninstall entries, each with the hive it is in. Call it as @(Get-Entries). Windows Installer
# lists this per-user package under HKLM, both for the runner's administrator and for the standard user in the
# last part of the test.
function Get-Entries {
    foreach ($key in 'HKCU:\Software\Microsoft', 'HKLM:\Software\Microsoft', 'HKLM:\Software\WOW6432Node\Microsoft') {
        foreach ($k in Get-ChildItem "$key\Windows\CurrentVersion\Uninstall" -ErrorAction Ignore) {
            if ($k.GetValue('DisplayName') -eq 'TradeCraft') {
                [pscustomobject]@{ Key = $k.Name; Publisher = $k.GetValue('Publisher'); InstallLocation = [string]$k.GetValue('InstallLocation')
                    NoModify = $k.GetValue('NoModify'); NoRepair = $k.GetValue('NoRepair') }
            }
        }
    }
}

function Assert-Installed([string]$version) {
    if (-not (Test-Path $exe)) { Assert $false "$exe is installed"; return }
    $said = (& $exe -version | Out-String).Trim()
    Assert ($said -match "(^|\s)$([regex]::Escape($version))(\s|$)") "the installed exe says it is ${version}: $said"
    Assert (Test-Path $shortcut) 'the Start menu has the shortcut'
    $link = (New-Object -ComObject Shell.Application).Namespace((Split-Path $shortcut)).ParseName((Split-Path -Leaf $shortcut))
    $id = $link.ExtendedProperty('System.AppUserModel.ID')
    Assert ("$id" -eq $BundleId) "the shortcut's AppUserModelID is ${BundleId}: $id"
    $entries = @(Get-Entries)
    $entries | ForEach-Object { Write-Host "uninstall entry: $($_.Key)" }
    Assert ($entries.Count -eq 1) "there is one uninstall entry ($($entries.Count))"
    if ($entries.Count -eq 0) { return }
    Assert ($entries[0].Publisher -eq 'TradeCraft contributors') 'its publisher is TradeCraft contributors'
    Assert ($entries[0].InstallLocation.TrimEnd('\') -eq $folder) "its InstallLocation is $folder"
    Assert ($entries[0].NoModify -eq 1 -and $entries[0].NoRepair -eq 1) 'Settings offers no Modify and no Repair for it'
    foreach ($f in 'LICENSE-MIT', 'LICENSE-APACHE', 'NOTICE', 'THIRD_PARTY_NOTICES.txt') {
        Assert (Test-Path (Join-Path $folder $f)) "$f is installed"
    }
    Assert (-not (Test-Path (Join-Path $folder 'portable.txt'))) 'the installed copy is not portable'
}

# Starts the installed app on a home of its own with two windows, one of them with a layout whose changes
# are not saved. Such a window refuses an ordinary close and asks. The state is one the app could have saved
# itself: its top level is the open layout's (TestTheInstallTestStartsOnAnOrdinaryState).
function Start-App([string]$name) {
    $appHome = Join-Path ([IO.Path]::GetTempPath()) "tradecraft-$name-$PID"
    $data = New-Item -ItemType Directory -Force (Join-Path $appHome 'data')
    [IO.File]::WriteAllText((Join-Path $data 'state.json'), @'
{"layout":"1","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,
"settings":{"syncCrosshair":true,"syncSymbol":false,"autosave":false},"layoutId":"A","layouts":{
"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"opened":9},
"B":{"name":"Beta","layout":"s","panes":[{"symbol":"BINANCE:ETHUSDT","tf":"1h"}],"active":0,"opened":5,
"draft":{"layout":"s","panes":[{"symbol":"BINANCE:SOLUSDT","tf":"1h"}],"active":0}}}}
'@)
    [IO.File]::WriteAllText((Join-Path $data 'desktop.json'), @'
{"windows":[{"frame":[40,40,700,500],"mode":"windowed","tabs":[{"layout":"A"}],"active":0},
{"frame":[120,120,700,500],"mode":"windowed","tabs":[{"layout":"B"}],"active":0}]}
'@)
    $p = Start-Process $exe -PassThru -ArgumentList "-home `"$appHome`" -port 0" `
        -RedirectStandardError (Join-Path $Logs "app-$name.log") -RedirectStandardOutput (Join-Path $Logs "app-$name.out.log")
    $null = $p.Handle
    $script:running = $p
    $deadline = (Get-Date).AddSeconds(60)
    while ([TradeCraft.Windows]::Visible($p.Id) -lt 2 -or -not (Test-Path (Join-Path $data 'tradecraft-app.json'))) {
        if ($p.HasExited -or (Get-Date) -gt $deadline) {
            Get-Content (Join-Path $Logs "app-$name.log") | Out-Host
            Get-ChildItem $data | Format-Table Name, Length | Out-Host
            throw "FAILED: TradeCraft shows $([TradeCraft.Windows]::Visible($p.Id)) windows, want two (has it exited: $($p.HasExited))"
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
    $closed = $app.Process.WaitForExit(15000)
    Assert $closed 'the running TradeCraft was closed'
    if (-not $closed) { $app.Process.Kill(); return }
    Get-Content (Join-Path $Logs "app-$($app.Name).log") | Out-Host
    Assert ($app.Process.ExitCode -eq 0) "it stopped by itself (exit code $($app.Process.ExitCode))"
    Assert (-not (Test-Path (Join-Path $app.Data 'tradecraft-app.json'))) 'it freed its data folder'
    Assert (@(Get-ChildItem $app.Data -Filter 'state.json.bad-*').Count -eq 0) 'it set no state aside as state.json.bad-<time>'
    $state = Get-Content -Raw (Join-Path $app.Data 'state.json') | ConvertFrom-Json
    Assert ($state.layouts.B.draft.panes[0].symbol -eq 'BINANCE:SOLUSDT') 'the unsaved layout is still there as a draft'
    Assert ($state.layouts.B.panes[0].symbol -eq 'BINANCE:ETHUSDT') 'the draft was not saved over the layout'
    $prefs = Get-Content -Raw (Join-Path $app.Data 'desktop.json') | ConvertFrom-Json
    Assert (@($prefs.windows).Count -eq 2) 'both windows come back at the next launch'
}

function Assert-Gone {
    Assert (-not (Test-Path $folder)) 'the program folder is gone'
    Assert (-not (Test-Path $shortcut)) 'the shortcut is gone'
    Assert (@(Get-Entries).Count -eq 0) 'the uninstall entry is gone'
    Assert (-not (Test-Path 'HKCU:\Software\TradeCraft')) 'the registry key is gone'
    Assert ((Test-Path $marker) -and (Get-Content -Raw $marker) -eq 'keep me') 'the data folder is as it was'
}

# The runner's own user is an administrator. This is the same MSI for one who isn't. Windows Server's default
# policy (DisableMsi) lets only administrators install an unmanaged MSI, so this runs on Windows 10 and 11.
function Test-StandardUser {
$shared = New-Item -ItemType Directory -Force (Join-Path $env:PUBLIC 'tradecraft-test')
Copy-Item $Release (Join-Path $shared 'tradecraft.msi')
Set-Content (Join-Path $shared 'as-user.ps1') @'
param([string]$Shared)
$ErrorActionPreference = 'Stop'
$r = [ordered]@{}
try {
    $me = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
    $r.Admin = $me.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
    $msi = Join-Path $Shared 'tradecraft.msi'
    $log = Join-Path $Shared 'standard-user'
    $r.Install = (Start-Process msiexec.exe -Wait -PassThru -ArgumentList "/i `"$msi`" /qn /l*v `"$log-install.log`"").ExitCode
    $exe = Join-Path $env:LOCALAPPDATA 'Programs\TradeCraft\tradecraft.exe'
    $r.Version = (& $exe -version | Out-String).Trim()
    $r.Entries = @('HKCU:\Software\Microsoft', 'HKLM:\Software\Microsoft', 'HKLM:\Software\WOW6432Node\Microsoft' |
        ForEach-Object { Get-ChildItem "$_\Windows\CurrentVersion\Uninstall" -ErrorAction Ignore } |
        Where-Object { $_.GetValue('DisplayName') -eq 'TradeCraft' } | ForEach-Object { $_.Name })
    Start-Sleep -Seconds 20 # the runner's monitor: see Wait-FilesUnused
    $r.Uninstall = (Start-Process msiexec.exe -Wait -PassThru -ArgumentList "/x `"$msi`" /qn /l*v `"$log-uninstall.log`"").ExitCode
    $r.Left = Test-Path $exe
} catch { $r.Error = "$_" }
$r | ConvertTo-Json | Set-Content (Join-Path $Shared 'result.json')
'@
$user = 'tradecraft-user'
$password = ConvertTo-SecureString -AsPlainText -Force ('Aa1!' + [guid]::NewGuid().ToString('N'))
New-LocalUser $user -Password $password | Out-Null
Add-LocalGroupMember -SID 'S-1-5-32-545' -Member $user -ErrorAction Ignore # Users
icacls $shared /grant "${user}:(OI)(CI)M" | Out-Null
$p = Start-Process (Get-Process -Id $PID).Path -PassThru -LoadUserProfile -UseNewEnvironment -WorkingDirectory $shared `
    -Credential ([pscredential]::new("$env:COMPUTERNAME\$user", $password)) `
    -ArgumentList "-NoProfile -ExecutionPolicy Bypass -File `"$shared\as-user.ps1`" -Shared `"$shared`""
$null = $p.Handle
if (-not $p.WaitForExit(240000)) { $p.Kill() }
Copy-Item (Join-Path $shared '*.log') $Logs -ErrorAction Ignore
$said = Join-Path $shared 'result.json'
Assert (Test-Path $said) 'the standard user ran the installer'
if (Test-Path $said) {
    Get-Content -Raw $said | Write-Host
    $r = Get-Content -Raw $said | ConvertFrom-Json -AsHashtable
    Assert ($r['Admin'] -eq $false) 'that user is no administrator'
    Assert ($r['Install'] -eq 0) 'the install succeeds'
    Assert ("$($r['Version'])".Contains($ReleaseVersion)) "the installed exe says it is $ReleaseVersion"
    Assert (@($r['Entries']).Count -eq 1) 'there is one uninstall entry'
    Assert ($r['Uninstall'] -eq 0 -and $r['Left'] -eq $false) 'the uninstall succeeds'
}
}
function Test-AppClosed {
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

    Write-Host '--- The final release over the candidate, with /passive, as the ArtCraft launcher runs it'
    Assert ((Invoke-Msi 'upgrade' "/i `"$Msi2`" /passive /norestart") -eq 0) 'the upgrade succeeds and asks for no restart'
    Assert-Installed '0.1.0'

    Write-Host '--- An older version is refused'
    Assert ((Invoke-Msi 'downgrade' "/i `"$Older`" /qn") -eq 1603) 'an older MSI is refused'
    Assert-Installed '0.1.0'

    Write-Host '--- An uninstall'
    Assert ((Invoke-Msi 'uninstall' "/x `"$Msi2`" /qn /norestart") -eq 0) 'the uninstall succeeds and asks for no restart'
    Assert-Gone

    Write-Host "--- The release's own MSI, $ReleaseVersion"
    Assert ((Invoke-Msi 'install-release' "/i `"$Release`" /qn") -eq 0) 'the install succeeds'
    Assert-Installed $ReleaseVersion
    Assert ((Invoke-Msi 'uninstall-release' "/x `"$Release`" /qn") -eq 0) 'the uninstall succeeds'
    Assert-Gone

    Write-Host '--- A user without administrator rights'
    $os = Get-CimInstance Win32_OperatingSystem
    if ($os.ProductType -eq 1) { Test-StandardUser }
    else { Write-Host "skipped: $($os.Caption) lets only administrators install an MSI" }
}

function Test-AppOpen {
    Write-Host '--- A first install, of the release candidate'
    Assert ((Invoke-Msi 'install-rc' "/i `"$Msi`" /qn") -eq 0) 'the install succeeds'

    Write-Host '--- The final release over the candidate, silently, while TradeCraft runs'
    $app = Start-App 'upgrade-silent'
    # 3010 would mean that files in use are replaced at the next restart.
    Assert ((Invoke-Msi 'upgrade-silent' "/i `"$Msi2`" /qn /norestart") -eq 0) 'the upgrade succeeds and asks for no restart'
    Assert-Stopped $app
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
    Assert-Gone
}

New-Item -ItemType Directory -Force $dataFolder | Out-Null
[IO.File]::WriteAllText($marker, 'keep me')
if ($AppOpen) { Test-AppOpen } else { Test-AppClosed }

if ($script:failed) { throw "$($script:failed.Count) checks failed" }
if ($Result) { Set-Content -Path $Result -Value 'passed' }
Write-Host 'The install tests passed.'
