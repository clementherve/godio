<#
.SYNOPSIS
    Installs godio for the current user, without administrator rights.

.DESCRIPTION
    Downloads godio.exe and godio-tray.exe from a GitHub release, checks them
    against the release's SHA256SUMS.txt, and installs them into
    %LOCALAPPDATA%\Programs\godio — the same place the NSIS installer uses, so
    the two can replace each other. Then, unless told otherwise: adds godio to
    the user PATH, makes Windows start it at sign-in, runs `godio setup`
    to download whisper.cpp and the models, and starts godio.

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
    # Do not start godio when Windows starts.
    [switch]$NoStartup,
    # Do not run `godio setup` (whisper.cpp and the models, about 1.5 GB).
    [switch]$NoSetup,
    # Do not start godio at the end.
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
        # The new binary asks the running one to save its recording and leave.
        # Versions up to 0.6.0 do not understand that and are stopped instead.
        Step "Closing the running godio"
        Start-Process -FilePath (Join-Path $staging "godio-tray.exe") -ArgumentList "--quit" -Wait
        Get-Process -Name "godio-tray" -ErrorAction SilentlyContinue | Stop-Process -Force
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

# --- Shortcut and start with Windows ------------------------------------------

function Shortcut($path, $target) {
    $shell = New-Object -ComObject WScript.Shell
    $lnk = $shell.CreateShortcut($path)
    $lnk.TargetPath = $target
    $lnk.WorkingDirectory = Split-Path $target
    $lnk.IconLocation = "$target,0"
    $lnk.Save()
}

Step "Creating the Start menu shortcut"
Shortcut (Join-Path ([Environment]::GetFolderPath("Programs")) "godio.lnk") $tray

# The same registry values as internal/autostart, which owns this setting once
# godio runs. The marker says the question has been settled.
$runKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
$ownKey = "HKCU:\Software\godio"
$oldShortcut = Join-Path ([Environment]::GetFolderPath("Startup")) "godio.lnk"
$settled = (Get-ItemProperty -Path $ownKey -ErrorAction SilentlyContinue).AutostartConfigured -eq 1
$current = (Get-ItemProperty -Path $runKey -ErrorAction SilentlyContinue).godio

function Settle {
    if (-not (Test-Path $ownKey)) { New-Item -Path $ownKey | Out-Null }
    New-ItemProperty -Path $ownKey -Name "AutostartConfigured" -PropertyType DWord -Value 1 -Force | Out-Null
}

if ($NoStartup) {
    Remove-Item -Force $oldShortcut -ErrorAction SilentlyContinue
    Remove-ItemProperty -Path $runKey -Name "godio" -ErrorAction SilentlyContinue
    Settle
} elseif ($settled -and -not $current) {
    Write-Host "    starting with Windows stays off, as you chose"
} elseif (-not $settled -and (Test-Path $oldShortcut)) {
    # From 0.6.0 or before: godio moves the shortcut itself at its first launch,
    # unless it was disabled in the Windows settings.
} else {
    Step "Starting godio with Windows"
    if (-not (Test-Path $runKey)) { New-Item -Path $runKey | Out-Null }
    New-ItemProperty -Path $runKey -Name "godio" -PropertyType String -Value "`"$tray`" --autostart" -Force | Out-Null
    Settle
}

# --- WebView2 -----------------------------------------------------------------

# The window is drawn by WebView2. Windows 11 has it, Windows 10 nearly always.
$client = "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
$webview = "HKLM:\SOFTWARE\WOW6432Node\$client", "HKCU:\Software\$client" |
    ForEach-Object { (Get-ItemProperty -Path $_ -ErrorAction SilentlyContinue).pv } |
    Where-Object { $_ -and $_ -ne "0.0.0.0" }
if (-not $webview) {
    Step "Installing Microsoft WebView2"
    $bootstrapper = Join-Path ([IO.Path]::GetTempPath()) ("webview2-" + [Guid]::NewGuid().ToString("N") + ".exe")
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "https://go.microsoft.com/fwlink/p/?LinkId=2124703" -OutFile $bootstrapper
        $signature = Get-AuthenticodeSignature $bootstrapper
        if ($signature.Status -ne "Valid" -or $signature.SignerCertificate.Subject -notmatch "O=Microsoft Corporation") {
            throw "the download is not signed by Microsoft"
        }
        $code = (Start-Process -FilePath $bootstrapper -ArgumentList "/silent", "/install" -Wait -PassThru).ExitCode
        if ($code -ne 0) { throw "its installer ended with code $code" }
    } catch {
        Write-Warning "WebView2 could not be installed ($_). godio will record, but cannot show its window."
    } finally {
        Remove-Item -Force $bootstrapper -ErrorAction SilentlyContinue
    }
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
    Step "Starting godio"
    Start-Process -FilePath $tray -WorkingDirectory $InstallDir
}

Write-Host ""
Write-Host "godio $tag is installed." -ForegroundColor Green
Write-Host "Configure it in its window (click the icon near the clock) or with: godio config ui"
Write-Host "Check everything with: godio doctor"
