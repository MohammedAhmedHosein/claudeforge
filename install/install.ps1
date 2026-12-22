# ClaudeForge installer for Windows (PowerShell 5.1 or 7).
#
#   irm https://raw.githubusercontent.com/MohammedAhmedHosein/claudeforge/main/install/install.ps1 | iex
#
# To read it first: Invoke-WebRequest <same URL> -OutFile install.ps1; notepad install.ps1; .\install.ps1
#
# It downloads one release archive and checksums.txt, verifies the archive's SHA-256 (and the
# signature on checksums.txt when cosign is installed), installs the binary, then runs
# `claudeforge install`. Environment variables match install.sh: CLAUDEFORGE_VERSION,
# CLAUDEFORGE_INSTALL_DIR, CLAUDEFORGE_NO_SETUP, CLAUDEFORGE_BASE_URL, CLAUDEFORGE_API_URL.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 3

$Repo = 'MohammedAhmedHosein/claudeforge'
$BaseUrl = if ($env:CLAUDEFORGE_BASE_URL) { $env:CLAUDEFORGE_BASE_URL } else { "https://github.com/$Repo/releases/download" }
$InstallDir = if ($env:CLAUDEFORGE_INSTALL_DIR) { $env:CLAUDEFORGE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\claudeforge\bin' }

function Say($Message) { Write-Host "claudeforge-install: $Message" }
function Die($Message) { throw "claudeforge-install: $Message" }

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$arch = switch ($env:PROCESSOR_ARCHITECTURE) { 'AMD64' { 'amd64' } 'ARM64' { 'arm64' } default { Die "unsupported processor $env:PROCESSOR_ARCHITECTURE" } }

$tag = $env:CLAUDEFORGE_VERSION
if (-not $tag) {
  $api = if ($env:CLAUDEFORGE_API_URL) { $env:CLAUDEFORGE_API_URL } else { "https://api.github.com/repos/$Repo/releases/latest" }
  $tag = (Invoke-RestMethod -UseBasicParsing -Uri $api).tag_name
}
if ($tag -notmatch '^v\d') { Die "unexpected release tag '$tag'" }
$archive = "claudeforge_$($tag.Substring(1))_windows_$arch.zip"

$work = Join-Path ([IO.Path]::GetTempPath()) ("claudeforge-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
try {
  Say "downloading $archive ($tag)"
  Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/$archive" -OutFile (Join-Path $work $archive)
  Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/checksums.txt" -OutFile (Join-Path $work 'checksums.txt')

  $line = Get-Content (Join-Path $work 'checksums.txt') | Where-Object { ($_ -split '\s+')[1] -in @($archive, "*$archive") } | Select-Object -First 1
  if (-not $line) { Die "checksums.txt has no entry for $archive" }
  $expected = ($line -split '\s+')[0].ToLowerInvariant()
  $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $work $archive)).Hash.ToLowerInvariant()
  if ($expected -ne $actual) { Die "checksum mismatch for ${archive}: refusing to install" }
  Say 'checksum verified'

  if (Get-Command cosign -ErrorAction SilentlyContinue) {
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/checksums.txt.sig" -OutFile (Join-Path $work 'checksums.txt.sig')
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/checksums.txt.pem" -OutFile (Join-Path $work 'checksums.txt.pem')
    & cosign verify-blob --certificate (Join-Path $work 'checksums.txt.pem') --signature (Join-Path $work 'checksums.txt.sig') `
      --certificate-identity "https://github.com/$Repo/.github/workflows/release.yml@refs/tags/$tag" `
      --certificate-oidc-issuer https://token.actions.githubusercontent.com (Join-Path $work 'checksums.txt') *> $null
    if ($LASTEXITCODE -ne 0) { Die 'signature verification failed: refusing to install' }
    Say 'signature verified'
  } else {
    Say 'cosign not found: verified the checksum only (install cosign to also verify the signature)'
  }

  Expand-Archive -Path (Join-Path $work $archive) -DestinationPath (Join-Path $work 'x') -Force
  $binary = Join-Path $work 'x\claudeforge.exe'
  if (-not (Test-Path $binary)) { Die 'the archive has no claudeforge.exe' }
  New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
  $target = Join-Path $InstallDir 'claudeforge.exe'
  if (Test-Path $target) { Copy-Item $target "$target.previous" -Force }
  Copy-Item $binary $target -Force
  Say "installed $(& $target --version) to $target"

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (-not (($userPath -split ';') -contains $InstallDir)) {
    [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$InstallDir"), 'User')
    Say "added $InstallDir to your user PATH; open a new terminal for Claude Code to see it"
  }
  $env:Path = "$InstallDir;$env:Path"

  if ($env:CLAUDEFORGE_NO_SETUP -eq '1') { Say 'skipped setup; run `claudeforge install` when ready' }
  else { & $target install; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE } }
} finally {
  Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
