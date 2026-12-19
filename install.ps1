# DREVK installer for Windows.
#
#   powershell -ExecutionPolicy Bypass -File install.ps1
#   irm https://raw.githubusercontent.com/Shikhyy/drevk/main/install.ps1 | iex
#
# Environment overrides:
#   $env:DREVK_VERSION      Release tag to install (default: latest stable)
#   $env:DREVK_INSTALL_DIR  Install directory (default: $env:LOCALAPPDATA\drevk\bin)
#
# Installs the drevk and mcp-gateway binaries only. No telemetry, no
# credentials, no PATH modification. Re-running upgrades in place.
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'

$Repo       = 'Shikhyy/drevk'
$Api        = "https://api.github.com/repos/$Repo/releases"
$RawBase    = "https://github.com/$Repo/releases/download"

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default {
        Write-Error "drevk: unsupported architecture: $env:PROCESSOR_ARCHITECTURE"
        exit 1
    }
}

$version = $env:DREVK_VERSION
if ([string]::IsNullOrWhiteSpace($version)) {
    Write-Host 'drevk: resolving latest stable release...' -ForegroundColor DarkGray
    try {
        $release = Invoke-RestMethod -Uri "$Api/latest" -Headers @{ 'User-Agent' = 'drevk-installer' }
        $version = $release.tag_name
    } catch {
        Write-Error "drevk: could not determine latest release; set `$env:DREVK_VERSION explicitly"
        exit 1
    }
} elseif ($version -notmatch '^v') {
    $version = "v$version"
}
if ([string]::IsNullOrWhiteSpace($version)) {
    Write-Error 'drevk: release tag is empty'
    exit 1
}

$installDir = if ($env:DREVK_INSTALL_DIR) { $env:DREVK_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'drevk\bin' }
$work = Join-Path ([System.IO.Path]::GetTempPath()) ("drevk-install-" + [System.Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work -Force | Out-Null

try {
    $tarball = "drevk_${version}_windows_${arch}.zip"
    $base = "$RawBase/$version"
    Write-Host "drevk: installing $version (windows/$arch)" -ForegroundColor DarkGray

    $zipPath = Join-Path $work $tarball
    try {
        Invoke-WebRequest -Uri "$base/$tarball" -OutFile $zipPath -UseBasicParsing
    } catch {
        Write-Error "drevk: release asset not found: $tarball (see https://github.com/$Repo/releases/tag/$version)"
        exit 1
    }
    $sumsPath = Join-Path $work 'checksums.txt'
    Invoke-WebRequest -Uri "$base/checksums.txt" -OutFile $sumsPath -UseBasicParsing

    # Verify the archive checksum before touching its contents.
    $expected = $null
    foreach ($line in Get-Content $sumsPath) {
        $parts = $line -split '\s+', 2
        if ($parts.Count -eq 2 -and $parts[1].Trim() -eq $tarball) { $expected = $parts[0].Trim().ToLowerInvariant(); break }
    }
    if (-not $expected) {
        Write-Error "drevk: no checksum entry for $tarball in checksums.txt"
        exit 1
    }
    $actual = (Get-FileHash -Algorithm SHA256 -Path $zipPath).Hash.ToLowerInvariant()
    if ($expected -ne $actual) {
        Write-Error "drevk: checksum mismatch for $tarball`n  expected: $expected`n  actual:   $actual"
        exit 1
    }
    Write-Host "drevk: checksum verified ($actual)" -ForegroundColor DarkGray

    # Validate archive entry names before extraction: single top-level
    # directory, no absolute paths, no parent traversal, forward slashes only.
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [System.IO.Compression.ZipFile]::OpenRead($zipPath)
    try {
        $names = @($zip.Entries | ForEach-Object { $_.FullName })
        $prefix = ($names | Where-Object { $_ -match '/' } | Select-Object -First 1) -replace '/.*$', ''
        if (-not $prefix) { Write-Error 'drevk: archive layout unexpected; refusing to extract'; exit 1 }
        foreach ($n in $names) {
            $norm = $n -replace '\\', '/'
            if ($norm -match '(^/|^[A-Za-z]:|(^|/)\.\./)') {
                Write-Error "drevk: archive contains unsafe path: $n"; exit 1
            }
            if ($norm -ne $prefix -and -not $norm.StartsWith("$prefix/")) {
                Write-Error "drevk: archive layout unexpected; refusing to extract"; exit 1
            }
        }
    } finally {
        $zip.Dispose()
    }

    $extractDir = Join-Path $work 'extract'
    Expand-Archive -Path $zipPath -DestinationPath $extractDir -Force
    $payload = Join-Path $extractDir $prefix

    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    foreach ($bin in 'drevk', 'mcp-gateway') {
        $src = Join-Path $payload $bin
        if (-not (Test-Path $src)) { Write-Error "drevk: archive is missing $bin"; exit 1 }
        $dst = Join-Path $installDir "$bin.exe"
        # Atomic-ish install: write temp file then move over the target.
        $tmp = "$dst.tmp"
        Copy-Item $src $tmp -Force
        Move-Item -Force $tmp $dst
    }

    $exe = Join-Path $installDir 'drevk.exe'
    $installedVersion = ''
    try { $installedVersion = (& $exe version | Select-Object -First 1) -replace '^drevk ', '' } catch {}
    Write-Host ''
    Write-Host "DREVK $($installedVersion -replace ' .*','') installed to $installDir"
    Write-Host ''
    Write-Host 'Try it:'
    Write-Host '  drevk version'
    Write-Host '  drevk list'
    Write-Host '  drevk init'
    Write-Host '  drevk rehearse --case s1-c1-benign'
    Write-Host ''
    Write-Host 'If drevk is not recognized, add this directory to your user PATH:'
    Write-Host "  `$env:Path = `"$installDir;`$env:Path`""
    Write-Host '(or add it permanently via System > Environment Variables)'
    Write-Host ''
    Write-Host 'Verify release integrity: see docs/INSTALL.md (checksums + cosign).'
} finally {
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
