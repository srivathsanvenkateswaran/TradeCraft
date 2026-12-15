<#
Signs the Windows files with the backend that the repository variable WINDOWS_SIGNING names:

    sign.ps1 -Backend none <file>...

`none` is the only backend there is, and it signs nothing: the owner hasn't chosen a signing service. Any
other name fails, so that a release never says it is signed when it isn't. The release workflow calls this
for the exe before it is packed, and for the MSI after. A backend added here ends with
`signtool verify /pa /v` on every file, reads its secrets in steps of the `windows` job that run in the
`release` environment only, and is one of build/release/info.go's signing states.
#>
param(
    [Parameter(Mandatory)][string]$Backend,
    [Parameter(Mandatory, ValueFromRemainingArguments)][string[]]$Files
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

foreach ($f in $Files) {
    if (-not (Test-Path -PathType Leaf $f)) { throw "sign.ps1: $f is not there" }
}
switch -CaseSensitive ($Backend) {
    'none' { Write-Host "Not signed (WINDOWS_SIGNING is none): $Files" }
    default { throw "sign.ps1: there is no signing backend $Backend; only none is written" }
}
