# Signs one file using the certificate chosen by build\sign.ps1.
# NSIS calls this through !finalize and !uninstfinalize.
param([Parameter(Mandatory = $true)][string]$Path)

$ErrorActionPreference = "Stop"
$signDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$active = Join-Path $signDir "signing\active.json"
if (-not (Test-Path $active)) { exit 0 }
$info = Get-Content $active -Raw | ConvertFrom-Json

& (Join-Path $signDir "sign.ps1") -Files $Path -Thumbprint $info.thumbprint -Quiet
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
