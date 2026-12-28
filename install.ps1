$ErrorActionPreference = "Stop"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$Repo = "Vladislavbro/vpntime"
$Asset = "vpntime-windows-amd64.exe"
$BaseUrl = "https://github.com/$Repo/releases/latest/download"

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("vpntime-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $TmpDir -Force | Out-Null

try {
    $ChecksumsPath = Join-Path $TmpDir "checksums.txt"
    $ExeTmpPath = Join-Path $TmpDir $Asset

    Write-Host "Downloading checksums..."
    Invoke-WebRequest -Uri "$BaseUrl/checksums.txt" -OutFile $ChecksumsPath -UseBasicParsing

    Write-Host "Downloading $Asset..."
    Invoke-WebRequest -Uri "$BaseUrl/$Asset" -OutFile $ExeTmpPath -UseBasicParsing

    $ExpectedHash = $null
    foreach ($line in Get-Content $ChecksumsPath) {
        if ($line -match '^\s*([0-9a-fA-F]{64})\s+\*?(.+?)\s*$') {
            if ($Matches[2] -eq $Asset) {
                $ExpectedHash = $Matches[1].ToLowerInvariant()
                break
            }
        }
    }
    if (-not $ExpectedHash) {
        throw "Checksum entry for $Asset not found."
    }

    $ActualHash = (Get-FileHash -Path $ExeTmpPath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($ActualHash -ne $ExpectedHash) {
        throw "SHA-256 mismatch for $Asset. Expected $ExpectedHash, got $ActualHash."
    }

    Get-Process -Name "vpntime" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue

    $InstallDir = Join-Path $env:LOCALAPPDATA "VPN Time Sync"
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $DestExe = Join-Path $InstallDir "vpntime.exe"
    Copy-Item -Path $ExeTmpPath -Destination $DestExe -Force

    $WshShell = New-Object -ComObject WScript.Shell

    $StartMenuDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
    $StartShortcut = $WshShell.CreateShortcut((Join-Path $StartMenuDir "VPN Time Sync.lnk"))
    $StartShortcut.TargetPath = $DestExe
    $StartShortcut.WorkingDirectory = $InstallDir
    $StartShortcut.Description = "VPN Time Sync"
    $StartShortcut.Save()

    $DesktopDir = [Environment]::GetFolderPath("Desktop")
    if ($DesktopDir) {
        $DesktopShortcut = $WshShell.CreateShortcut((Join-Path $DesktopDir "VPN Time Sync.lnk"))
        $DesktopShortcut.TargetPath = $DestExe
        $DesktopShortcut.WorkingDirectory = $InstallDir
        $DesktopShortcut.Description = "VPN Time Sync"
        $DesktopShortcut.Save()
    }

    Write-Host ""
    Write-Host "Installed: $DestExe"
    Write-Host "Shortcuts created on Desktop and Start Menu."
}
finally {
    Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
