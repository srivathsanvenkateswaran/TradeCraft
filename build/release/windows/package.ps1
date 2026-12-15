<#
Packs a built tradecraft.exe, as the portable zip or as the per-user MSI, and prints the file's path:

    package.ps1 -Zip -Version 0.1.0 -Arch x64 -Exe bin/x64/tradecraft.exe -Out out
    package.ps1 -Msi -Version 0.1.0 -Arch x64 -Exe bin/x64/tradecraft.exe -Out out -Wix <wix.exe> -BundleId <id>

The names come from `go run ./build/release name`. Run it from the repository's root, after the exe is
signed (sign.ps1).
#>
param(
    [switch]$Zip,
    [switch]$Msi,
    [Parameter(Mandatory)][string]$Version,
    [Parameter(Mandatory)][ValidateSet('x64', 'arm64')][string]$Arch,
    [Parameter(Mandatory)][string]$Exe,
    [Parameter(Mandatory)][string]$Out,
    [string]$Wix,
    [string]$BundleId
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ($Zip -eq $Msi) { throw 'package.ps1: give one of -Zip and -Msi' }
if ($Version -cnotmatch '^(\d+\.\d+\.\d+)(-[0-9A-Za-z.]+)?$') { throw "package.ps1: $Version is not a version" }
$numeric = $Matches[1]
if (-not (Test-Path -PathType Leaf $Exe)) { throw "package.ps1: $Exe is not there" }
$root = (Get-Location).Path
$notices = Join-Path $root 'internal/notices/THIRD_PARTY_NOTICES.txt'

$kind = if ($Zip) { 'portable.zip' } else { 'msi' }
$name = go run ./build/release name -app tradecraft -os windows -arch $Arch -kind $kind -version $Version
if ($LASTEXITCODE -ne 0) { throw 'package.ps1: no name for the file' }
New-Item -ItemType Directory -Force $Out | Out-Null
$target = Join-Path (Resolve-Path $Out).Path $name
Remove-Item -Force -ErrorAction Ignore $target

if ($Zip) {
    # The exe is at the top, with no folder around the files: the ArtCraft launcher looks for it there. The
    # files get the commit's time, so a second run gives the same bytes.
    $epoch = if ($env:SOURCE_DATE_EPOCH) { $env:SOURCE_DATE_EPOCH } else { git log -1 --format=%ct }
    $time = [DateTimeOffset]::FromUnixTimeSeconds([long]$epoch)
    $files = [ordered]@{
        'LICENSE-APACHE'          = Join-Path $root 'LICENSE-APACHE'
        'LICENSE-MIT'             = Join-Path $root 'LICENSE-MIT'
        'NOTICE'                  = Join-Path $root 'NOTICE'
        'THIRD_PARTY_NOTICES.txt' = $notices
        'portable.txt'            = Join-Path $PSScriptRoot 'portable.txt'
        'tradecraft.exe'          = (Resolve-Path $Exe).Path
    }
    $archive = [IO.Compression.ZipFile]::Open($target, 'Create')
    try {
        foreach ($f in $files.GetEnumerator()) {
            $entry = $archive.CreateEntry($f.Key, 'SmallestSize')
            $entry.LastWriteTime = $time
            $to = $entry.Open()
            $from = [IO.File]::OpenRead($f.Value)
            try { $from.CopyTo($to) } finally { $from.Dispose(); $to.Dispose() }
        }
    } finally { $archive.Dispose() }
} else {
    if (-not $Wix -or $BundleId -cnotmatch '^[A-Za-z0-9.-]+$') { throw 'package.ps1: -Msi needs -Wix and -BundleId' }
    $parts = $numeric.Split('.') | ForEach-Object { [int]$_ }
    if ($parts[0] -gt 255 -or $parts[1] -gt 255 -or $parts[2] -gt 65535) { throw "package.ps1: Windows Installer can't hold the version $numeric" }
    $work = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
    New-Item -ItemType Directory $work | Out-Null
    try {
        & $Wix build (Join-Path $PSScriptRoot 'tradecraft.wxs') -arch $Arch -o $target -pdbtype none -intermediatefolder $work `
            -d "Version=$numeric" -d "BundleId=$BundleId" -d "Exe=$((Resolve-Path $Exe).Path)" -d "Root=$root" -d "Notices=$notices" | Out-Host
        if ($LASTEXITCODE -ne 0) { throw 'package.ps1: wix build failed' }
        # Windows Installer's own checks. Two warn of what is meant here: ICE61 of an upgrade between equal
        # versions, ICE91 of files that a per-machine install would not give to every user.
        & $Wix msi validate $target -sice ICE61 -sice ICE91 -intermediatefolder $work | Out-Host
        if ($LASTEXITCODE -ne 0) { throw 'package.ps1: the MSI does not pass validation' }
    } finally { Remove-Item -Recurse -Force $work }
}
$target
