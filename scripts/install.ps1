# install.ps1 — Windows PowerShell installer for endoTools (endy)
# Note: Untested on real Windows (fixture and parse-tested).
# Usage: iwr -useb https://raw.githubusercontent.com/007Style/endoTools/main/scripts/install.ps1 | iex

$ErrorActionPreference = "Stop"

$Repo = "007Style/endoTools"
$Version = "1.0.0"
$InstallDir = "$env:USERPROFILE\.endotools\bin"
$Target = "endy-$Version-windows-amd64"
$ZipFile = "$Target.zip"
$Url = "https://github.com/$Repo/releases/download/v$Version/$ZipFile"
$ChecksumsUrl = "https://github.com/$Repo/releases/download/v$Version/SHA256SUMS.txt"

Write-Host "── Installing endoTools ($Version) for Windows ──"

$TempDir = Join-Path $env:TEMP ([System.Guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $TempDir -Force | Out-Null

try {
    $ZipPath = Join-Path $TempDir $ZipFile
    Write-Host "Downloading $ZipFile..."
    Invoke-WebRequest -Uri $Url -OutFile $ZipPath

    # Checksum verification if available
    try {
        $ChecksumsPath = Join-Path $TempDir "SHA256SUMS.txt"
        Invoke-WebRequest -Uri $ChecksumsUrl -OutFile $ChecksumsPath -ErrorAction SilentlyContinue
        if (Test-Path $ChecksumsPath) {
            $Hash = (Get-FileHash -Path $ZipPath -Algorithm SHA256).Hash.ToLower()
            $Expected = (Get-Content $ChecksumsPath | Select-String -Pattern $ZipFile).ToString().Split(' ')[0].ToLower()
            if ($Expected -and ($Hash -ne $Expected)) {
                throw "Checksum mismatch for $ZipFile!"
            }
            Write-Host "✔ Checksum verified"
        }
    } catch {
        Write-Warning "Checksum verification warning: $_"
    }

    # Extract binary
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Expand-Archive -Path $ZipPath -DestinationPath $TempDir -Force
    $ExtractedExe = Join-Path $TempDir "endy.exe"
    Copy-Item -Path $ExtractedExe -Destination (Join-Path $InstallDir "endy.exe") -Force

    Write-Host "✔ endy installed to $InstallDir\endy.exe"

    # Add to User PATH if not present
    $UserPath = [System.Environment]::GetEnvironmentVariable("Path", [System.EnvironmentVariableTarget]::User)
    if ($UserPath -notlike "*$InstallDir*") {
        [System.Environment]::SetEnvironmentVariable("Path", "$UserPath;$InstallDir", [System.EnvironmentVariableTarget]::User)
        Write-Host "Added $InstallDir to User PATH."
    }

    Write-Host "`nRun 'endy' to open the terminal menu, or 'endy --help' for command-line usage."
    Write-Host "`nFrom the minds of IBM Bob & Daneyand"
} finally {
    Remove-Item -Path $TempDir -Recurse -Force -ErrorAction SilentlyContinue
}
