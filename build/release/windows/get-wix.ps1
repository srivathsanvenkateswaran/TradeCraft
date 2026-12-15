<#
Installs WiX 5.0.2 into a folder of its own and prints the path of its wix.exe:

    get-wix.ps1 -Into <folder>

The package is downloaded from nuget.org and checked against the SHA-256 below before anything of it runs.
WiX 5 is the last version without the maintenance fee that WiX 6 and later ask of those who make money with
it; its licence is the MS-RL. Nothing of WiX goes into the MSI: no extension and no custom action of it is
used.
#>
param([Parameter(Mandatory)][string]$Into)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$version = '5.0.2'
$sha256 = 'f30ef0c74e2a986126539c5780be93ac24e8136eaf723b1937b26272703ae173'

$feed = Join-Path $Into 'feed'
$tool = Join-Path $Into 'tool'
New-Item -ItemType Directory -Force $feed | Out-Null
$package = Join-Path $feed "wix.$version.nupkg"
Invoke-WebRequest "https://api.nuget.org/v3-flatcontainer/wix/$version/wix.$version.nupkg" -OutFile $package -MaximumRetryCount 3 -RetryIntervalSec 5
$got = (Get-FileHash -Algorithm SHA256 $package).Hash.ToLowerInvariant()
if ($got -ne $sha256) { throw "get-wix.ps1: wix $version has the SHA-256 $got, expected $sha256" }

# A configuration of its own, so that the checked file is the only package there is.
$config = Join-Path $Into 'nuget.config'
Set-Content $config "<configuration><packageSources><clear /><add key=`"checked`" value=`"$feed`" /></packageSources></configuration>"
dotnet tool install wix --version $version --tool-path $tool --configfile $config | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'get-wix.ps1: dotnet tool install failed' }
(Get-ChildItem $tool -File -Filter 'wix*' | Select-Object -First 1).FullName
