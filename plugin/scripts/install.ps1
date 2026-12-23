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
# Before that it checks the prerequisites, Git and Claude Code 2.1.300 or newer, and offers to
# install the missing ones (Git with winget, Claude Code with Anthropic's official installer):
# CLAUDEFORGE_YES=1 installs them without asking, CLAUDEFORGE_NO_PREREQS=1 skips the check, and
# CLAUDEFORGE_CLAUDE_INSTALLER_URL replaces Anthropic's installer URL (mirrors and tests).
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

# Prerequisites. Claude Code's Bash tool needs Git Bash and the skill catalog needs git; ClaudeForge
# needs Claude Code 2.1.300 or newer. The plan is shown and missing ones are installed with the
# user's consent. Without a console to ask, nothing is installed unless CLAUDEFORGE_YES=1.
function Add-UserPath([string]$Dir, [string]$What) {
  # Saves $Dir on the user PATH so new terminals find $What (Windows only; CLAUDEFORGE_NO_PATH=1 skips).
  if ($env:OS -ne 'Windows_NT' -or $env:CLAUDEFORGE_NO_PATH -eq '1') { return }
  $userPath = [string][Environment]::GetEnvironmentVariable('Path', 'User')
  if (($userPath -split ';') -contains $Dir) { return }
  [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$Dir"), 'User')
  Step (Icon 0x1F517 '-') 'PATH' "added $Dir to your user PATH so new terminals find $What; open a new terminal to use it"
}
$ClaudeReady = $true
if ($env:CLAUDEFORGE_NO_PREREQS -ne '1') {
  $MinClaude = [version]'2.1.300'
  $ClaudeInstaller = if ($env:CLAUDEFORGE_CLAUDE_INSTALLER_URL) { $env:CLAUDEFORGE_CLAUDE_INSTALLER_URL } else { 'https://claude.ai/install.ps1' }
  if ($ClaudeInstaller -match '[@''"`\s]' -or ($ClaudeInstaller -notmatch '^https://' -and $ClaudeInstaller -notmatch '^http://(127\.0\.0\.1|localhost)(:\d+)?/')) {
    Die "refusing the Claude Code installer URL $ClaudeInstaller"
  }
  $OnWindows = $env:OS -eq 'Windows_NT'
  $UserHome = if ($env:USERPROFILE) { $env:USERPROFILE } else { $HOME }
  $ClaudeBin = Join-Path (Join-Path $UserHome '.local') 'bin' # where Anthropic's installer puts claude
  # Programs installed just now are not on this window's PATH yet: re-read the saved PATHs. (On
  # Windows the name is Path, in any case; elsewhere, where the installer is tested, it is PATH.)
  $PathName = if ($OnWindows) { 'Path' } else { 'PATH' }
  function Update-SessionPath {
    $sep = [IO.Path]::PathSeparator
    $parts = @([string][Environment]::GetEnvironmentVariable($PathName, 'Process') -split [regex]::Escape([string]$sep))
    if ($OnWindows) {
      foreach ($scope in 'Machine', 'User') {
        $value = [Environment]::GetEnvironmentVariable('Path', $scope)
        if ($value) { $parts += $value -split ';' }
      }
    }
    $parts += $ClaudeBin
    [Environment]::SetEnvironmentVariable($PathName, (($parts | Where-Object { $_ } | Select-Object -Unique) -join $sep), 'Process')
  }
  function Find-Claude {
    # A real program (claude.exe, or npm's claude.cmd), never a .ps1 shim, alias or function: those
    # can be blocked by the execution policy or behave differently.
    $cmd = Get-Command claude -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cmd) { return $cmd.Source }
    return $null
  }
  function Get-ClaudeVersion([string]$Path) {
    # $null when the version cannot be read; the caller then trusts the program it found.
    $ErrorActionPreference = 'Continue'
    $out = ''
    try { $out = [string](& $Path --version 2>$null | Select-Object -First 1) } catch { }
    if ($out -match '(\d+\.\d+\.\d+)') { return [version]$Matches[1] }
    return $null
  }
  function Show-Claude { if ($claudeVersion) { "Claude Code $claudeVersion" } else { 'Claude Code (version not readable)' } }
  Update-SessionPath
  $needGit = -not (Get-Command git -ErrorAction SilentlyContinue)
  $claudePath = Find-Claude
  $claudeVersion = if ($claudePath) { Get-ClaudeVersion $claudePath } else { $null }
  $tooOld = [bool]($claudeVersion -and $claudeVersion -lt $MinClaude)
  $needs = @()
  if ($needGit) { $needs += 'Git' }
  if (-not $claudePath) { $needs += 'Claude Code' }
  elseif ($tooOld) { $needs += "a newer Claude Code (found $claudeVersion, needs $MinClaude+)" }
  if ($needs.Count -eq 0) {
    Step (Icon 0x2705 '+') 'Ready' "$(Show-Claude) and Git found"
  } else {
    Step (Icon 0x1F9F0 '!') 'Needs' ($needs -join ', ')
    $yes = $env:CLAUDEFORGE_YES -eq '1'
    $ask = -not $yes -and $Fancy -and -not [Console]::IsInputRedirected -and $env:CLAUDEFORGE_STYLE -ne 'fancy'
    if ($yes -or $ask) {
      Write-Host '     This will:'
      if ($needGit) {
        if (Get-Command winget -ErrorAction SilentlyContinue) { Write-Host '       Git:          run: winget install --id Git.Git (accepts the winget source and Git license agreements; Windows may ask for administrator permission)' }
        else { Write-Host '       Git:          nothing (winget is missing): install Git from https://git-scm.com/downloads/win' }
      }
      if (-not $claudePath) { Write-Host ("       Claude Code:  download and run Anthropic's installer from $ClaudeInstaller" + $(if ($OnWindows -and $env:CLAUDEFORGE_NO_PATH -ne '1') { ', and add its folder to your user PATH' } else { '' })) }
      elseif ($tooOld) { Write-Host '       Claude Code:  run: claude update' }
    }
    if ($ask) {
      # A console started with -NonInteractive cannot prompt: treat that as "no".
      try { $answer = Read-Host '     Go ahead? [Y/n]'; $yes = $answer -notmatch '^\s*n' } catch { $yes = $false }
    }
    if (-not $yes) {
      Step (Icon 0x1F4A1 '-') 'Skipped' 'install them yourself, then run `claudeforge install` (or run this again after: $env:CLAUDEFORGE_YES=''1''):'
      if ($needGit) { Write-Host '     Git:         winget install --id Git.Git -e   (or https://git-scm.com/downloads/win)' }
      if (-not $claudePath -or $tooOld) { Write-Host '     Claude Code: irm https://claude.ai/install.ps1 | iex   (or: claude update)' }
    } else {
      if ($needGit) {
        if (Get-Command winget -ErrorAction SilentlyContinue) {
          Step (Icon 0x1F4E5 '-') 'Git' 'installing Git for Windows with winget (its license terms apply)'
          try { & winget install --id Git.Git --exact --source winget --silent --accept-package-agreements --accept-source-agreements } catch { }
          Update-SessionPath
        }
        if (Get-Command git -ErrorAction SilentlyContinue) { Step (Icon 0x2705 '+') 'Git' 'installed' }
        else { Step (Icon 0x1F7E1 '!') 'Git' 'not installed: get it from https://git-scm.com/downloads/win (Claude Code then uses PowerShell for commands)' }
      }
      if (-not $claudePath) {
        Step (Icon 0x1F4E5 '-') 'Claude' "installing Claude Code with Anthropic's installer ($ClaudeInstaller)"
        # A separate PowerShell, so the installer's own exit cannot close this window.
        $exe = if ($PSVersionTable.PSEdition -eq 'Desktop') { 'powershell.exe' } elseif ($OnWindows) { 'pwsh.exe' } else { 'pwsh' }
        $shell = Join-Path $PSHOME $exe # PowerShell itself, even when an editor or app hosts this script
        try { & $shell -NoProfile -Command { param($u) Invoke-RestMethod -UseBasicParsing -Uri $u | Invoke-Expression } -args $ClaudeInstaller } catch { }
        Update-SessionPath
      } elseif ($tooOld) {
        Step (Icon 0x1F504 '-') 'Claude' "updating Claude Code $claudeVersion"
        try { & $claudePath update } catch { }
      }
      $claudePath = Find-Claude
      $claudeVersion = if ($claudePath) { Get-ClaudeVersion $claudePath } else { $null }
      $tooOld = [bool]($claudeVersion -and $claudeVersion -lt $MinClaude)
      if ($claudePath -and -not $tooOld) { Step (Icon 0x2705 '+') 'Claude' (Show-Claude) }
      elseif ($claudePath) { Step (Icon 0x1F7E1 '!') 'Claude' "Claude Code $claudeVersion is older than $MinClaude and could not be updated: run ``claude update``" }
      else { Step (Icon 0x1F7E1 '!') 'Claude' 'Claude Code is still missing: see https://code.claude.com/docs/en/setup' }
    }
    $ClaudeReady = [bool]($claudePath -and -not $tooOld)
  }
  # Claude Code in its usual folder but not on the saved PATH: new terminals would not find it.
  if ($OnWindows -and (Test-Path (Join-Path $ClaudeBin 'claude.exe'))) { Add-UserPath $ClaudeBin 'claude' }
}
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

  Add-UserPath $InstallDir 'claudeforge'
  $env:Path = "$InstallDir;$env:Path"

  if ($env:CLAUDEFORGE_NO_SETUP -eq '1') { Step (Icon 0x1F389 '*') 'Done' 'skipped connecting to Claude Code; run `claudeforge install` when ready' }
  elseif (-not $ClaudeReady) { Step (Icon 0x1F389 '*') 'Done' 'ClaudeForge is installed; once Claude Code is installed, open a new PowerShell and run `claudeforge install`' }
  else {
    if ($Fancy) { Write-Host '' }
    # In a console, the guided setup asks what to add; otherwise install the recommended set.
    $mode = if ($Fancy -and -not [Console]::IsInputRedirected -and $env:CLAUDEFORGE_STYLE -ne 'fancy') { 'setup' } else { 'install' }
    & $target $mode
    if ($LASTEXITCODE -ne 0) {
      # `exit` would close the window of someone who ran `irm | iex`, hiding the error.
      if ($PSCommandPath) { exit $LASTEXITCODE } else { throw "claudeforge-install: setup ended with exit code $LASTEXITCODE; run ``claudeforge install`` to try again" }
    }
  }
} finally {
  Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
