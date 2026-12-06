<#
.SYNOPSIS
    Installs godio for the current user, without administrator rights.

.DESCRIPTION
    Downloads godio.exe and godio-tray.exe from a GitHub release, checks them
    against the release's SHA256SUMS.txt, and installs them into
    %LOCALAPPDATA%\Programs\godio — the same place the NSIS installer uses, so
    the two can replace each other. Then, unless told otherwise: adds godio to
    the user PATH, creates Start menu and startup shortcuts, runs `godio setup`
    to download whisper.cpp and the models, and starts the tray.

    Running it again upgrades in place.

.EXAMPLE
    irm https://raw.githubusercontent.com/clementherve/godio/main/scripts/install.ps1 | iex

.EXAMPLE
    & ([scriptblock]::Create((irm https://raw.githubusercontent.com/clementherve/godio/main/scripts/install.ps1))) -Version v1.4.0 -NoSetup
#>
[CmdletBinding()]
param(
    # Release tag to install, such as v1.4.0. Defaults to the latest release.
    [string]$Version = "latest",
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA "Programs\godio"),
    # Do not add the install directory to the user PATH.
    [switch]$NoPath,
    # Do not start the tray when Windows starts.
    [switch]$NoStartup,
    # Do not run `godio setup` (whisper.cpp and the models, about 1.5 GB).
    [switch]$NoSetup,
    # Do not start the tray at the end.
    [switch]$NoLaunch
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue" # Invoke-WebRequest is far slower with it
# Windows PowerShell 5.1 still defaults to TLS 1.0, which GitHub refuses.
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$Repo = "clementherve/godio"
$Binaries = @("godio.exe", "godio-tray.exe")

function Step($msg) { Write-Host "==> $msg" -ForegroundColor Cyan }

if ($env:OS -ne "Windows_NT") {
    throw "install.ps1 is for Windows. On macOS or Linux, use scripts/install.sh."
}
if (-not [Environment]::Is64BitOperatingSystem) {
    throw "godio is published for 64-bit Windows only."
}

# --- Find the release ---------------------------------------------------------

$api = if ($Version -eq "latest") {
    "https://api.github.com/repos/$Repo/releases/latest"
} else {
    "https://api.github.com/repos/$Repo/releases/tags/$Version"
}
Step "Looking up release $Version"
$release = Invoke-RestMethod -Uri $api -Headers @{ "User-Agent" = "godio-installer" }
$tag = $release.tag_name
Write-Host "    $tag"

function AssetUrl($name) {
    $asset = $release.assets | Where-Object { $_.name -eq $name } | Select-Object -First 1
    if (-not $asset) { throw "Release $tag has no $name." }
    return $asset.browser_download_url
}

# --- Download and verify ------------------------------------------------------

$staging = Join-Path ([IO.Path]::GetTempPath()) ("godio-install-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $staging | Out-Null
try {
    Step "Downloading"
    foreach ($name in $Binaries + "SHA256SUMS.txt") {
        Write-Host "    $name"
        Invoke-WebRequest -UseBasicParsing -Uri (AssetUrl $name) -OutFile (Join-Path $staging $name)
    }

    Step "Verifying checksums"
    $sums = @{}
    foreach ($line in Get-Content (Join-Path $staging "SHA256SUMS.txt")) {
        $parts = $line.Trim() -split "\s+", 2
        if ($parts.Count -eq 2) { $sums[$parts[1].TrimStart("*")] = $parts[0].ToLower() }
    }
    foreach ($name in $Binaries) {
        if (-not $sums.ContainsKey($name)) { throw "SHA256SUMS.txt does not list $name; refusing to install it." }
        $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $staging $name)).Hash.ToLower()
        if ($actual -ne $sums[$name]) {
            throw "$name does not match its published checksum (expected $($sums[$name]), got $actual). Nothing was installed."
        }
        Write-Host "    $name OK"
    }

    # --- Install --------------------------------------------------------------

    # The running tray locks its executable: it has to go before the copy.
    $running = Get-Process -Name "godio-tray" -ErrorAction SilentlyContinue
    if ($running) {
        Step "Closing the running tray"
        $running | Stop-Process
        $running | Wait-Process -Timeout 10 -ErrorAction SilentlyContinue
    }

    Step "Installing into $InstallDir"
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    foreach ($name in $Binaries) {
        Copy-Item -Force (Join-Path $staging $name) (Join-Path $InstallDir $name)
    }
} finally {
    Remove-Item -Recurse -Force $staging -ErrorAction SilentlyContinue
}

$exe  = Join-Path $InstallDir "godio.exe"
$tray = Join-Path $InstallDir "godio-tray.exe"

# --- Shortcuts ----------------------------------------------------------------

function Shortcut($path, $target) {
    $shell = New-Object -ComObject WScript.Shell
    $lnk = $shell.CreateShortcut($path)
    $lnk.TargetPath = $target
    $lnk.WorkingDirectory = Split-Path $target
    $lnk.IconLocation = "$target,0"
    $lnk.Save()
}

Step "Creating shortcuts"
Shortcut (Join-Path ([Environment]::GetFolderPath("Programs")) "godio.lnk") $tray
$startup = Join-Path ([Environment]::GetFolderPath("Startup")) "godio.lnk"
if ($NoStartup) {
    Remove-Item -Force $startup -ErrorAction SilentlyContinue
} else {
    Shortcut $startup $tray
}

# --- PATH ---------------------------------------------------------------------

if (-not $NoPath) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not $userPath) { $userPath = "" }
    if (($userPath -split ";") -notcontains $InstallDir) {
        Step "Adding $InstallDir to the user PATH"
        $newPath = (($userPath.TrimEnd(";"), $InstallDir) -join ";").TrimStart(";")
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Write-Host "    open a new terminal for it to take effect"
    }
    $env:Path = "$env:Path;$InstallDir"
}

# --- Dependencies and first start --------------------------------------------

if (-not $NoSetup) {
    Step "Installing whisper.cpp and the models (godio setup)"
    & $exe setup
    if ($LASTEXITCODE -ne 0) {
        Write-Warning "godio setup did not finish; run it again with: godio setup"
    }
}

if (-not $NoLaunch) {
    Step "Starting the tray"
    Start-Process -FilePath $tray -WorkingDirectory $InstallDir
}

Write-Host ""
Write-Host "godio $tag is installed." -ForegroundColor Green
Write-Host "Configure it from the tray icon (Configuration > Settings...) or with: godio config ui"
Write-Host "Check everything with: godio doctor"
