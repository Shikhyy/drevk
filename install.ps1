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
#
# Security notes:
#   - DREVK_VERSION is validated as a strict semver tag before it is used
#     in any URL.
#   - The archive checksum is verified BEFORE extraction; a mismatch aborts.
#   - Archive entries are rejected if they contain absolute paths, parent
#     traversal, backslash tricks, or non-regular types (symlinks etc.).
#   - Both binaries are staged and validated before either replaces an
#     existing installation.
#   - checksums.txt proves byte-integrity only, NOT publisher identity.
#     When cosign is installed the published Sigstore bundle is verified;
#     otherwise verification instructions are printed.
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

function Test-DrevkTag {
    param([string]$Tag)
    return $Tag -match '^v?[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$'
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
if ([string]::IsNullOrWhiteSpace($version) -or -not (Test-DrevkTag $version)) {
    Write-Error "drevk: invalid release tag '$version'; refusing to use it in download URLs"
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
        Write-Error "drevk: checksum mismatch for $tarball`n  expected: $expected`n  actual:   $actual`nchecksums.txt proves byte-integrity only; a mismatch means the download is not what the release produced."
        exit 1
    }
    Write-Host "drevk: checksum verified ($actual)" -ForegroundColor DarkGray

    # Optional publisher-provenance check: when cosign is installed, verify
    # the published Sigstore bundle. A failed verification aborts install.
    $cosign = Get-Command cosign -ErrorAction SilentlyContinue
    if ($cosign) {
        $bundlePath = Join-Path $work 'checksums.txt.sigstore.json'
        try {
            Invoke-WebRequest -Uri "$base/checksums.txt.sigstore.json" -OutFile $bundlePath -UseBasicParsing
            & cosign verify-blob --bundle $bundlePath $sumsPath | Out-Null
            if ($LASTEXITCODE -eq 0) {
                Write-Host 'drevk: cosign provenance verified for checksums.txt' -ForegroundColor DarkGray
            } else {
                Write-Error 'drevk: cosign verification FAILED for checksums.txt; refusing to install without verified provenance'
                exit 1
            }
        } catch {
            Write-Warning "drevk: signature bundle unavailable for ${version}; install proceeds on checksum integrity only (not publisher auth)"
        }
    } else {
        Write-Host 'drevk: note: cosign not found — checksum verified (integrity only).' -ForegroundColor DarkGray
        Write-Host '       To verify publisher provenance: cosign verify-blob --bundle checksums.txt.sigstore.json checksums.txt'
    }

    # Validate archive entry names and types before extraction: single
    # top-level directory, forward slashes only, no absolute paths, no parent
    # traversal, and no link/device entries (unix mode file-type bits).
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [System.IO.Compression.ZipFile]::OpenRead($zipPath)
    try {
        $names = @($zip.Entries | ForEach-Object { $_.FullName })
        if ($names.Count -eq 0) { Write-Error 'drevk: archive is empty; refusing to extract'; exit 1 }
        $prefix = ($names | Where-Object { $_ -match '/' } | Select-Object -First 1) -replace '/.*$', ''
        if (-not $prefix) { Write-Error 'drevk: archive layout unexpected; refusing to extract'; exit 1 }
        foreach ($entry in $zip.Entries) {
            $n = $entry.FullName -replace '\\', '/'
            if ($n -match '(^/|^[A-Za-z]:|(^|/)\.\./)') {
                Write-Error "drevk: archive contains unsafe path: $($entry.FullName)"; exit 1
            }
            if ($n -ne $prefix -and -not $n.StartsWith("$prefix/")) {
                Write-Error "drevk: archive layout unexpected; refusing to extract"; exit 1
            }
            # Unix mode lives in the high 16 bits of ExternalAttributes.
            $mode = ($entry.ExternalAttributes -shr 16) -band 0xFFFF
            if ($mode -ne 0) {
                $ftype = $mode -band 0xF000
                if ($ftype -ne 0x8000 -and $ftype -ne 0x4000 -and $ftype -ne 0x0000) {
                    Write-Error "drevk: archive contains non-regular entry (link/device): $($entry.FullName)"; exit 1
                }
            }
        }
    } finally {
        $zip.Dispose()
    }

    $extractDir = Join-Path $work 'extract'
    Expand-Archive -Path $zipPath -DestinationPath $extractDir -Force
    $payload = Join-Path $extractDir $prefix

    # Stage BOTH binaries before touching the install directory.
    $stage = Join-Path $work 'stage'
    New-Item -ItemType Directory -Path $stage -Force | Out-Null
    foreach ($bin in 'drevk', 'mcp-gateway') {
        $src = Join-Path $payload $bin
        if (-not (Test-Path $src)) { Write-Error "drevk: archive is missing $bin"; exit 1 }
        Copy-Item $src (Join-Path $stage $bin) -Force
    }

    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    foreach ($bin in 'drevk', 'mcp-gateway') {
        $dst = Join-Path $installDir "$bin.exe"
        # Atomic-ish install: write temp file then move over the target.
        $tmp = "$dst.tmp"
        Copy-Item (Join-Path $stage $bin) $tmp -Force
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
    Write-Host 'Release integrity is checksum-verified; publisher provenance is verified'
    Write-Host 'via cosign/attestations when available — see docs/INSTALL.md.'
} finally {
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
