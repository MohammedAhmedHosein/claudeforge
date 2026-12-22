# ClaudeForge installer for Windows (PowerShell 5.1 or 7).
#
#   irm https://raw.githubusercontent.com/MohammedAhmedHosein/claudeforge/main/install/install.ps1 | iex
#
# To read it first: Invoke-WebRequest <same URL> -OutFile install.ps1; notepad install.ps1; .\install.ps1
#
# It downloads one release archive and checksums.txt, verifies the archive's SHA-256 (and the
# signature on checksums.txt when cosign is installed), installs the binary, then runs
# `claudeforge install`. Environment variables match install.sh: CLAUDEFORGE_VERSION,
# CLAUDEFORGE_INSTALL_DIR, CLAUDEFORGE_NO_SETUP, CLAUDEFORGE_BASE_URL, CLAUDEFORGE_API_URL, plus
# CLAUDEFORGE_NO_PATH=1 to leave the user PATH alone and CLAUDEFORGE_STYLE=plain|fancy.
# The file is pure ASCII so Windows PowerShell 5.1 reads it correctly; icons and the logo are
# built from character codes.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 3

$Repo = 'MohammedAhmedHosein/claudeforge'
$BaseUrl = if ($env:CLAUDEFORGE_BASE_URL) { $env:CLAUDEFORGE_BASE_URL } else { "https://github.com/$Repo/releases/download" }
$InstallDir = if ($env:CLAUDEFORGE_INSTALL_DIR) { $env:CLAUDEFORGE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\claudeforge\bin' }

# Looks: a logo, icons and colour in a terminal; plain lines when output is redirected.
$Fancy = ($env:CLAUDEFORGE_STYLE -eq 'fancy') -or (($env:CLAUDEFORGE_STYLE -ne 'plain') -and -not [Console]::IsOutputRedirected)
$Emoji = $Fancy -and (($env:CLAUDEFORGE_STYLE -eq 'fancy') -or $env:WT_SESSION -or $env:TERM_PROGRAM)
function Icon([int]$Code, [string]$Plain) { if ($Emoji) { [char]::ConvertFromUtf32($Code) } else { $Plain } }
function Step($Icon, $Label, $Message) {
  if (-not $Fancy) { Write-Host "claudeforge-install: ${Label}: $Message"; return }
  Write-Host "  $Icon " -NoNewline
  Write-Host $Label.PadRight(12) -NoNewline -ForegroundColor White
  Write-Host " $Message"
}
function Logo {
  if (-not $Fancy) { Write-Host 'ClaudeForge installer'; return }
  $l = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('4pWU4pWQ4pWX4pSsICDilIzilIDilJDilKwg4pSs4pSM4pSs4pSQ4pSM4pSA4pSQCuKVkSAg4pSCICDilJzilIDilKTilIIg4pSCIOKUguKUguKUnOKUpCAK4pWa4pWQ4pWd4pS04pSA4pSY4pS0IOKUtOKUlOKUgOKUmOKUgOKUtOKUmOKUlOKUgOKUmArilZTilZDilZfilIzilIDilJDilKzilIDilJDilIzilIDilJDilIzilIDilJAK4pWg4pWjIOKUgiDilILilJzilKzilJjilIIg4pSs4pSc4pSkIArilZogIOKUlOKUgOKUmOKUtOKUlOKUgOKUlOKUgOKUmOKUlOKUgOKUmA==')) -split "`n"
  $side = @('', 'installer', 'the engineering framework for Claude Code')
  Write-Host ''
  for ($i = 0; $i -lt 3; $i++) {
    Write-Host "  $($l[$i])" -NoNewline -ForegroundColor Magenta
    Write-Host $l[$i + 3] -NoNewline -ForegroundColor Cyan
    Write-Host "   $($side[$i])" -ForegroundColor DarkGray
  }
  Write-Host ''
}
function Die($Message) { throw "claudeforge-install: $Message" }

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
Logo
if ($BaseUrl -match '@') { Die "refusing a download URL with credentials or an @ in it: $BaseUrl" }
if ($BaseUrl -notmatch '^https://' -and $BaseUrl -notmatch '^http://(127\.0\.0\.1|localhost)(:\d+)?(/|$)') { Die "refusing to download over an insecure connection: $BaseUrl" }
$arch = switch ($env:PROCESSOR_ARCHITECTURE) { 'AMD64' { 'amd64' } 'ARM64' { 'arm64' } default { Die "unsupported processor $env:PROCESSOR_ARCHITECTURE" } }

$tag = $env:CLAUDEFORGE_VERSION
if (-not $tag) {
  $api = if ($env:CLAUDEFORGE_API_URL) { $env:CLAUDEFORGE_API_URL } else { "https://api.github.com/repos/$Repo/releases/latest" }
  $tag = (Invoke-RestMethod -UseBasicParsing -Uri $api).tag_name
}
if ($tag -notmatch '^v\d') { Die "unexpected release tag '$tag'" }
Step (Icon 0x1F4BB '-') 'System' "Windows $arch"
Step (Icon 0x1F516 '-') 'Release' ($tag + $(if (-not $env:CLAUDEFORGE_VERSION) { ' (latest)' } else { '' }))
$archive = "claudeforge_$($tag.Substring(1))_windows_$arch.zip"

$work = Join-Path ([IO.Path]::GetTempPath()) ("claudeforge-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
try {
  Step (Icon 0x1F4E5 '-') 'Downloading' $archive
  Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/$archive" -OutFile (Join-Path $work $archive)
  $pinned = $env:CLAUDEFORGE_CHECKSUMS_FILE
  if ($pinned) {
    if (-not (Test-Path $pinned)) { Die "the pinned checksums file $pinned does not exist" }
    Copy-Item $pinned (Join-Path $work 'checksums.txt')
  } else {
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/checksums.txt" -OutFile (Join-Path $work 'checksums.txt')
  }

  $line = Get-Content (Join-Path $work 'checksums.txt') | Where-Object { ($_ -split '\s+')[1] -in @($archive, "*$archive") } | Select-Object -First 1
  if (-not $line) { Die "checksums.txt has no entry for $archive" }
  $expected = ($line -split '\s+')[0].ToLowerInvariant()
  $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $work $archive)).Hash.ToLowerInvariant()
  if ($expected -ne $actual) { Die "checksum mismatch for ${archive}: refusing to install" }
  if ($pinned) { Step (Icon 0x1F510 '-') 'Verified' 'SHA-256 matches the checksum pinned in the plugin' }
  else { Step (Icon 0x1F510 '-') 'Verified' 'SHA-256 checksum matches the release' }

  if ($pinned) {
    # the checksums came with the plugin itself, so the release's signature adds nothing
  } elseif (Get-Command cosign -ErrorAction SilentlyContinue) {
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/checksums.txt.sig" -OutFile (Join-Path $work 'checksums.txt.sig')
    Invoke-WebRequest -UseBasicParsing -Uri "$BaseUrl/$tag/checksums.txt.pem" -OutFile (Join-Path $work 'checksums.txt.pem')
    & cosign verify-blob --certificate (Join-Path $work 'checksums.txt.pem') --signature (Join-Path $work 'checksums.txt.sig') `
      --certificate-identity "https://github.com/$Repo/.github/workflows/release.yml@refs/tags/$tag" `
      --certificate-oidc-issuer https://token.actions.githubusercontent.com (Join-Path $work 'checksums.txt') *> $null
    if ($LASTEXITCODE -ne 0) { Die 'signature verification failed: refusing to install' }
    Step (Icon 0x1F510 '-') 'Signed' 'release signature verified with cosign'
  } else {
    Step (Icon 0x1F7E1 '!') 'Signature' 'skipped: cosign is not installed, so only the checksum was verified'
  }

  Expand-Archive -Path (Join-Path $work $archive) -DestinationPath (Join-Path $work 'x') -Force
  $binary = Join-Path $work 'x\claudeforge.exe'
  if (-not (Test-Path $binary)) { Die 'the archive has no claudeforge.exe' }
  New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
  $target = Join-Path $InstallDir 'claudeforge.exe'
  $kept = Test-Path $target
  if ($kept) { Copy-Item $target "$target.previous" -Force }
  Copy-Item $binary $target -Force
  Step (Icon 0x1F4E6 '-') 'Installed' "$(& $target --version) at $target"
  if ($kept) { Step (Icon 0x23EA '-') 'Kept' 'the previous version, for `claudeforge rollback`' }

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if ($env:CLAUDEFORGE_NO_PATH -ne '1' -and -not (($userPath -split ';') -contains $InstallDir)) {
    [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$InstallDir"), 'User')
    Step (Icon 0x1F517 '-') 'PATH' "added $InstallDir to your user PATH; open a new terminal to use it"
  }
  $env:Path = "$InstallDir;$env:Path"

  if ($env:CLAUDEFORGE_NO_SETUP -eq '1') { Step (Icon 0x1F389 '*') 'Done' 'skipped connecting to Claude Code; run `claudeforge install` when ready' }
  else {
    if ($Fancy) { Write-Host '' }
    # In a console, the guided setup asks what to add; otherwise install the recommended set.
    $mode = if ($Fancy -and -not [Console]::IsInputRedirected -and $env:CLAUDEFORGE_STYLE -ne 'fancy') { 'setup' } else { 'install' }
    & $target $mode; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
  }
} finally {
  Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
