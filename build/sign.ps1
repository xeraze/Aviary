# Signs Aviary binaries.
#
# By default it creates (once) a self-signed code-signing certificate for
# "xeraze" in the current user's certificate store. That proves the files were
# not modified after signing, but it does NOT remove the Windows SmartScreen
# warning: only an OV/EV certificate with reputation does that. To use a real
# certificate, pass -Pfx and -PfxPassword (or -Thumbprint of an installed cert).
#
# Usage:
#   build\sign.ps1 -Files dist\Aviary\Aviary.exe
#   build\sign.ps1 -Files a.exe,b.exe -Pfx cert.pfx -PfxPassword secret
param(
    [string[]]$Files = @(),
    [string]$Pfx = "",
    [string]$PfxPassword = "",
    [string]$Thumbprint = "",
    [switch]$Timestamp,
    [switch]$Quiet
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$signDir = Join-Path $root "build\signing"
New-Item -ItemType Directory -Force -Path $signDir | Out-Null

function Find-SignTool {
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $kits = "C:\Program Files (x86)\Windows Kits\10\bin"
    if (Test-Path $kits) {
        $found = Get-ChildItem $kits -Recurse -Filter signtool.exe -ErrorAction SilentlyContinue |
            Where-Object { $_.FullName -match '\\x64\\signtool\.exe$' } |
            Sort-Object FullName -Descending |
            Select-Object -First 1
        if ($found) { return $found.FullName }
        $found = Get-ChildItem $kits -Recurse -Filter signtool.exe -ErrorAction SilentlyContinue |
            Sort-Object FullName -Descending | Select-Object -First 1
        if ($found) { return $found.FullName }
    }
    throw "signtool.exe not found. Install the Windows SDK or add signtool to PATH."
}

$signtool = Find-SignTool

if ($Pfx) {
    if (-not (Test-Path $Pfx)) { throw "PFX not found: $Pfx" }
    $secure = ConvertTo-SecureString $PfxPassword -AsPlainText -Force
    $cert = Import-PfxCertificate -FilePath $Pfx -CertStoreLocation Cert:\CurrentUser\My `
        -Password $secure -ExportPolicy Exportable
} elseif ($Thumbprint) {
    $cert = Get-ChildItem "Cert:\CurrentUser\My\$Thumbprint" -ErrorAction Stop
} else {
    $cert = Get-ChildItem Cert:\CurrentUser\My |
        Where-Object { $_.Subject -eq "CN=xeraze" -and $_.HasPrivateKey -and $_.NotAfter -gt (Get-Date) } |
        Sort-Object NotAfter -Descending | Select-Object -First 1
    if (-not $cert) {
        if (-not $Quiet) { Write-Host "Creating a self-signed code-signing certificate (CN=xeraze)..." }
        $cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject "CN=xeraze" `
            -CertStoreLocation Cert:\CurrentUser\My -HashAlgorithm SHA256 `
            -KeyExportPolicy Exportable -KeyLength 3072 -NotAfter (Get-Date).AddYears(5)
        Export-Certificate -Cert $cert -FilePath (Join-Path $signDir "xeraze-codesign.cer") | Out-Null
    }
}

$info = [ordered]@{
    thumbprint = $cert.Thumbprint
    subject    = $cert.Subject
    notAfter   = $cert.NotAfter.ToString("o")
    signtool   = $signtool
    timestamp  = [bool]$Timestamp
}
$info | ConvertTo-Json | Set-Content -Path (Join-Path $signDir "active.json") -Encoding UTF8

foreach ($file in $Files) {
    if (-not (Test-Path $file)) { throw "File not found: $file" }
    if (-not $Quiet) { Write-Host "Signing $(Split-Path -Leaf $file)..." }
    $signArgs = @("sign", "/sha1", $cert.Thumbprint, "/fd", "SHA256")
    if ($Timestamp) {
        $signArgs += @("/td", "SHA256", "/tr", "http://timestamp.digicert.com")
    }
    $signArgs += (Resolve-Path $file).Path
    & $signtool @signArgs | Out-Null
    if ($LASTEXITCODE -ne 0 -and $Timestamp) {
        if (-not $Quiet) { Write-Host "Timestamp server unavailable, signing without a timestamp." }
        $plain = @("sign", "/sha1", $cert.Thumbprint, "/fd", "SHA256", (Resolve-Path $file).Path)
        & $signtool @plain | Out-Null
    }
    if ($LASTEXITCODE -ne 0) { throw "signtool failed for $file (exit $LASTEXITCODE)" }
    $sig = Get-AuthenticodeSignature $file
    if ($sig.Status -ne "Valid") {
        Write-Host "  warning: signature status is $($sig.Status)"
    } elseif (-not $Quiet) {
        Write-Host "  signed: $($sig.SignerCertificate.Subject)"
    }
}

if (-not $Quiet) {
    Write-Host "Certificate: $($cert.Subject) [$($cert.Thumbprint)]"
    if (-not $Pfx) {
        Write-Host "Public certificate: $(Join-Path $signDir 'xeraze-codesign.cer')"
        Write-Host "This is a self-signed certificate: SmartScreen will still warn until the app earns reputation or is signed with an OV/EV certificate."
    }
}
