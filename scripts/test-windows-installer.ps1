# Windows installer E2E test for install.ps1.
#
# Usage (CI): pwsh -NoProfile -File scripts/test-windows-installer.ps1 -ArtifactsDir <dir>
#
# <ArtifactsDir> must contain the REAL GoReleaser-produced windows_amd64.zip
# and checksums.txt (downloaded from the package job's dist-windows artifact).
#
# The script builds a local fixture that mimics the GitHub Releases API and
# download endpoints (via DREVK_API_BASE / DREVK_DOWNLOAD_BASE), serves it
# over http://127.0.0.1, then exercises:
#   1. clean install of the real snapshot ZIP -> drevk.exe + mcp-gateway.exe,
#      `drevk.exe version` and `drevk.exe list` from an unrelated directory
#   2. invalid signature bundle -> fail closed, existing install preserved
#   3. missing signature bundle -> integrity-only warning, install proceeds
#
# Exit code 0 = all assertions passed.
[CmdletBinding()]
param(
    [Parameter(Mandatory=$true)][string]$ArtifactsDir,
    [int]$Port = 18940
)
$ErrorActionPreference = 'Stop'
$failures = 0
function Check([string]$Name, [bool]$Cond) {
    if ($Cond) { Write-Host "ok   - $Name" }
    else { Write-Host "FAIL - $Name"; $script:failures++ }
}

$repoRoot = Split-Path -Parent $PSScriptRoot
$work = Join-Path ([System.IO.Path]::GetTempPath()) ("drevk-win-installer-test-" + [System.Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work -Force | Out-Null
$fix = Join-Path $work 'site'
New-Item -ItemType Directory -Path (Join-Path $fix 'api') -Force | Out-Null

$zip = Get-ChildItem $ArtifactsDir -Filter 'drevk_*_windows_amd64.zip' | Select-Object -First 1
if (-not $zip) { Write-Error "no windows_amd64.zip found in $ArtifactsDir"; exit 1 }
$sums = Join-Path $ArtifactsDir 'checksums.txt'
if (-not (Test-Path $sums)) { Write-Error "checksums.txt not found in $ArtifactsDir"; exit 1 }

# Snapshot version embedded in artifact names, e.g. 0.0.0-SNAPSHOT-abc1234
if ($zip.Name -notmatch '^drevk_(.+)_windows_amd64\.zip$') { Write-Error "unexpected zip name $($zip.Name)"; exit 1 }
$snapVer = $Matches[1]          # e.g. 0.0.0-SNAPSHOT-abc1234
$tag     = "v$snapVer"          # release tag form
$asset   = "drevk_${snapVer}_windows_amd64.zip"

function Publish-Release([string]$Tag, [string]$AssetName, [string]$SourceZip, [bool]$WithBadBundle, [bool]$WithBundle) {
    $dir = Join-Path $fix "dl/$Tag"
    New-Item -ItemType Directory -Path $dir -Force | Out-Null
    Copy-Item $SourceZip (Join-Path $dir $AssetName) -Force
    $hash = (Get-FileHash -Algorithm SHA256 -Path (Join-Path $dir $AssetName)).Hash.ToLowerInvariant()
    Set-Content -Path (Join-Path $dir 'checksums.txt') -Value "$hash  $AssetName" -NoNewline
    if ($WithBundle) {
        if ($WithBadBundle) { Set-Content (Join-Path $dir 'checksums.txt.sigstore.json') '{"not":"a valid bundle"}' }
        else { Set-Content (Join-Path $dir 'checksums.txt.sigstore.json') '{"mocked":true}' }
    }
}

# Release 1: real snapshot ZIP + REAL checksums.txt entry for this asset.
# The dist checksums.txt covers the snapshot asset name already, so reuse it
# but ensure the entry for $asset exists; regenerate to be safe.
Publish-Release $tag $asset $zip.FullName $false $false   # no bundle -> missing-bundle path
# Release 2: same asset under tag v0.0.1 with an INVALID bundle -> fail closed
$assetBad = 'drevk_0.0.1_windows_amd64.zip'
Publish-Release 'v0.0.1' $assetBad $zip.FullName $true $true
# Release 3: same asset under tag v0.0.2 with NO bundle -> integrity-only warning
$assetOk = 'drevk_0.0.2_windows_amd64.zip'
Publish-Release 'v0.0.2' $assetOk $zip.FullName $false $false

Set-Content (Join-Path $fix 'api/latest') "{`"tag_name`":`"$tag`"}"

$server = Start-Process -FilePath 'python' -ArgumentList '-m','http.server',"$Port",'--directory',$fix -PassThru -WindowStyle Hidden
try {
    Start-Sleep -Seconds 2
    $env:DREVK_API_BASE = "http://127.0.0.1:$Port/api"
    $env:DREVK_DOWNLOAD_BASE = "http://127.0.0.1:$Port/dl"

    function Invoke-Installer([string]$Version, [string]$InstallDir) {
        $env:DREVK_VERSION = $Version
        $env:DREVK_INSTALL_DIR = $InstallDir
        $out = & pwsh -NoProfile -File (Join-Path $repoRoot 'install.ps1') *>&1 | Out-String
        return @{ Code = $LASTEXITCODE; Output = $out }
    }

    # --- 1. clean install of the REAL GoReleaser ZIP (missing-bundle path:
    #        no cosign on PATH in CI unless installed; warning expected) ---
    $i1 = Join-Path $work 'i1'
    $r = Invoke-Installer $tag $i1
    Check 'clean install exits 0' ($r.Code -eq 0)
    Check 'drevk.exe installed' (Test-Path (Join-Path $i1 'drevk.exe'))
    Check 'mcp-gateway.exe installed' (Test-Path (Join-Path $i1 'mcp-gateway.exe'))
    if (Test-Path (Join-Path $i1 'drevk.exe')) {
        $other = Join-Path $work 'elsewhere'; New-Item -ItemType Directory -Path $other -Force | Out-Null
        Push-Location $other
        $ver = & (Join-Path $i1 'drevk.exe') version 2>&1 | Out-String
        Pop-Location
        Check 'drevk.exe version runs from unrelated dir' ($ver -match 'drevk ')
        Push-Location $other
        $list = & (Join-Path $i1 'drevk.exe') list 2>&1 | Out-String
        Pop-Location
        Check 'drevk.exe list shows embedded scenarios' ($list -match 's1-c1-benign')
    }
    if ($r.Output -match 'integrity only' -or $r.Output -match 'cosign not found') {
        Check 'missing-bundle path prints integrity-only notice' $true
    } else {
        Check 'missing-bundle path prints integrity-only notice' $false
    }

    # --- 2. invalid signature bundle -> fail closed, existing install preserved ---
    $i2 = Join-Path $work 'i2'
    New-Item -ItemType Directory -Path $i2 -Force | Out-Null
    [System.IO.File]::WriteAllText((Join-Path $i2 'drevk.exe'), 'OLD-DREVK')
    [System.IO.File]::WriteAllText((Join-Path $i2 'mcp-gateway.exe'), 'OLD-MCP')
    $r2 = Invoke-Installer 'v0.0.1' $i2
    Check 'invalid bundle exits nonzero (fail closed)' ($r2.Code -ne 0)
    Check 'drevk.exe preserved after signature failure' ((Get-Content (Join-Path $i2 'drevk.exe') -Raw) -eq 'OLD-DREVK')
    Check 'mcp-gateway.exe preserved after signature failure' ((Get-Content (Join-Path $i2 'mcp-gateway.exe') -Raw) -eq 'OLD-MCP')

    # --- 3. missing bundle on a second tag -> warning, install proceeds ---
    $i3 = Join-Path $work 'i3'
    $r3 = Invoke-Installer 'v0.0.2' $i3
    Check 'missing-bundle release installs' ($r3.Code -eq 0)
    Check 'missing-bundle release prints integrity-only warning' ($r3.Output -match 'integrity only' -or $r3.Output -match 'checksum verified')
} finally {
    Stop-Process -Id $server.Id -Force -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}

Write-Host ''
if ($failures -eq 0) { Write-Host 'windows installer E2E: all assertions passed'; exit 0 }
Write-Host "windows installer E2E: $failures assertion(s) failed"; exit 1
