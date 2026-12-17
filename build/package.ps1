# Builds dist\Aviary and, when NSIS is available, dist\Aviary-Setup-<version>.exe.
param(
    [string]$Out,
    [switch]$NoInstaller,
    [switch]$NoSign
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
if (-not $Out) { $Out = Join-Path $root "dist\Aviary" }

# 1. Manager
Write-Host "Building the manager..."
& cmd /c "`"$(Join-Path $root 'manager\build.cmd')`""
$manager = Join-Path $root "manager\Aviary.exe"
if ($LASTEXITCODE -ne 0 -or -not (Test-Path $manager)) { throw "Manager build failed" }

# 2. Fresh output folder and the Go core
if (Test-Path $Out) { Remove-Item -Recurse -Force $Out }
$core = Join-Path $Out "core"
New-Item -ItemType Directory -Force -Path $core | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $Out "plugins") | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $Out "data") | Out-Null

Write-Host "Building the core agent..."
Push-Location (Join-Path $root "agent")
try {
    & go build -trimpath -ldflags "-s -w -H=windowsgui" -o (Join-Path $core "aviary-agent.exe") .
    if ($LASTEXITCODE -ne 0) { throw "Agent build failed" }
} finally {
    Pop-Location
}

Copy-Item $manager (Join-Path $Out "Aviary.exe") -Force
foreach ($name in @("Microsoft.Web.WebView2.Core.dll", "Microsoft.Web.WebView2.WinForms.dll", "WebView2Loader.dll")) {
    Copy-Item (Join-Path $root "manager\$name") $core -Force
}
Copy-Item (Join-Path $root "plugins\*") (Join-Path $Out "plugins") -Recurse -Force
foreach ($doc in @("README.md", "LICENSE", "TRADEMARK.md", "SECURITY.md", "PRIVACY.md", "THIRD_PARTY.md")) {
    Copy-Item (Join-Path $root $doc) $Out -Force
}

# 3. Signature (self-signed by default; pass a PFX to build\sign.ps1 for a real cert)
if (-not $NoSign) {
    & (Join-Path $root "build\sign.ps1") -Files (Join-Path $Out "Aviary.exe"), (Join-Path $core "aviary-agent.exe")
}

Write-Host "Portable build ready: $Out"

# 4. Installer
if (-not $NoInstaller) {
    $makensis = Get-Command makensis -ErrorAction SilentlyContinue
    if (-not $makensis) {
        Write-Host "NSIS not found - skipping the installer. Install it with: scoop install nsis"
    } else {
        Push-Location $root
        try {
            if ($NoSign) {
                & $makensis.Source "installer\setup.nsi"
            } else {
                $ps = Join-Path $env:SystemRoot "System32\WindowsPowerShell\v1.0\powershell.exe"
                $signFile = Join-Path $root "build\sign-file.ps1"
                & $makensis.Source "/DSIGN_PS=$ps" "/DSIGN_SCRIPT=$signFile" "installer\setup.nsi"
            }
            if ($LASTEXITCODE -ne 0) { throw "NSIS build failed" }
        } finally {
            Pop-Location
        }
        $versionMatch = Select-String -Path (Join-Path $root "installer\setup.nsi") -Pattern '^!define VERSION "([^"]+)"' | Select-Object -First 1
        $version = if ($versionMatch) { $versionMatch.Matches[0].Groups[1].Value } else { "0.0.0" }
        $setup = Join-Path $root "dist\Aviary-Setup-$version.exe"
        if (-not $NoSign -and (Test-Path $setup)) {
            $sig = Get-AuthenticodeSignature $setup
            Write-Host "Installer signature: $($sig.Status) ($($sig.SignerCertificate.Subject))"
        }
        if (Test-Path $setup) {
            Write-Host ("Installer: {0} ({1:N1} MB)" -f $setup, ((Get-Item $setup).Length / 1MB))
        }
    }
}
