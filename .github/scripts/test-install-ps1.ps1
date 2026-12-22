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

  Set-Content -Path (Join-Path $root "$tag\checksums.txt") -Value ("0" * 64 + "  $name")
  $refused = $false
  try { & ./install/install.ps1 } catch { $refused = $_.Exception.Message -match 'checksum mismatch' }
  if (-not $refused) { throw 'a tampered archive was not refused' }
  Write-Host 'install.ps1: ok'
} finally {
  Stop-Process -Id $server.Id -Force
}
