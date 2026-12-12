# Exercise only the download boundary, without network, installation or PATH edits.
$ErrorActionPreference = 'Stop'
$fixture = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString())
$env:TEMP = $fixture
$requests = New-Object System.Collections.ArrayList
function Invoke-WebRequest {
  param([Uri]$Uri, [string]$OutFile)
  $null = $requests.Add($Uri.AbsoluteUri)
  throw 'stub stopped download'
}
try {
  $dir = New-Item -ItemType Directory -Force -Path "$fixture/scripts"
  $null = New-Item -ItemType Directory -Force -Path "$fixture/plugins/assay"
  $bootstrap = Join-Path $dir.FullName 'bootstrap-windows.ps1'
  Copy-Item "$PSScriptRoot/../../scripts/bootstrap-windows.ps1" $bootstrap
  $manifest = "$fixture/plugins/assay/paired-versions.yaml"
  $asset = 'statusgen-windows-amd64.exe'
  $hash = 'a' * 64
  function Check-Request([string]$Tag, [string]$File, [hashtable]$Extra, [int]$Count) {
    Set-Content -LiteralPath $manifest -Value "statusgen:`n  platforms:`n    windows-amd64: $File $Tag $hash"
    try { & $bootstrap -Dest $fixture -Arch amd64 -Tag $Tag @Extra }
    catch {
      if ($Count -eq 1 -and $_.Exception.Message -ne 'stub stopped download') { throw }
    }
    if ($requests.Count -ne $Count) { throw 'unexpected request count' }
  }
  Check-Request 'v1.2.3' $asset @{ ManifestPath = $manifest } 0
  Check-Request 'v1.2' $asset @{} 0
  Check-Request 'v1.2.3' 'other.exe' @{} 0
  Check-Request 'v1.2.3' $asset @{} 1
  if ($requests[0] -cne "https://github.com/medici-finance/assay/releases/download/v1.2.3/$asset") {
    throw 'unexpected release URL'
  }
  'Bootstrap download checks passed'
} finally {
  Remove-Item -Recurse -Force -LiteralPath $fixture
}
