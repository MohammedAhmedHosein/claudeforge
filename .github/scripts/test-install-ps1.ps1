# CI check for install/install.ps1: build a fake release from the real binary, serve it locally,
# install from it, then tamper with the checksum and expect a refusal.
$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ("cf-release-" + [Guid]::NewGuid())
$tag = 'v9.9.9'
New-Item -ItemType Directory -Force -Path (Join-Path $root $tag) | Out-Null
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$name = "claudeforge_9.9.9_windows_$arch.zip"
go build -o (Join-Path $root 'claudeforge.exe') ./cmd/claudeforge
Compress-Archive -Path (Join-Path $root 'claudeforge.exe') -DestinationPath (Join-Path $root "$tag\$name")
$hash = (Get-FileHash -Algorithm SHA256 (Join-Path $root "$tag\$name")).Hash.ToLowerInvariant()
Set-Content -Path (Join-Path $root "$tag\checksums.txt") -Value "$hash  $name"
$server = Start-Process python -ArgumentList '-m', 'http.server', '8765', '--directory', $root -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 2
try {
  $env:CLAUDEFORGE_BASE_URL = 'http://127.0.0.1:8765'
  $env:CLAUDEFORGE_VERSION = $tag
  $env:CLAUDEFORGE_NO_SETUP = '1'
  $env:CLAUDEFORGE_NO_PREREQS = '1'
  $env:CLAUDEFORGE_INSTALL_DIR = Join-Path $root 'bin'
  & ./install/install.ps1
  if (-not (Test-Path (Join-Path $root 'bin\claudeforge.exe'))) { throw 'binary was not installed' }

  # The prerequisite step on real Windows: an npm-style claude.cmd next to a claude.ps1 that reports
  # another version; the .cmd must be the one read. Output is captured, so nothing is installed.
  $fake = Join-Path $root 'fake-claude'
  New-Item -ItemType Directory -Force -Path $fake | Out-Null
  Set-Content -Path (Join-Path $fake 'claude.cmd') -Value '@echo 2.1.400 (Claude Code)'
  Set-Content -Path (Join-Path $fake 'claude.ps1') -Value 'Write-Output "1.0.0 (Claude Code)"'
  $savedPath = $env:Path
  try {
    $env:CLAUDEFORGE_NO_PREREQS = ''
    $env:CLAUDEFORGE_NO_PATH = '1'
    $env:CLAUDEFORGE_STYLE = 'plain'
    $env:Path = "$fake;$env:Path"
    $out = & ./install/install.ps1 *>&1 | Out-String
    if ($out -notmatch 'Claude Code 2\.1\.400') { throw "the npm-style claude.cmd was not used:`n$out" }
    Remove-Item (Join-Path $fake 'claude.cmd')
    $out = & ./install/install.ps1 *>&1 | Out-String
    if ($out -notmatch 'Needs: .*Claude Code' -or $out -notmatch 'Skipped') { throw "a missing Claude Code was not reported:`n$out" }
  } finally {
    $env:Path = $savedPath
    $env:CLAUDEFORGE_NO_PREREQS = '1'
  }

  Set-Content -Path (Join-Path $root "$tag\checksums.txt") -Value ("0" * 64 + "  $name")
  $refused = $false
  try { & ./install/install.ps1 } catch { $refused = $_.Exception.Message -match 'checksum mismatch' }
  if (-not $refused) { throw 'a tampered archive was not refused' }
  Write-Host 'install.ps1: ok'
} finally {
  Stop-Process -Id $server.Id -Force
}
