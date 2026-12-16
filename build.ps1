param(
    [string]$GOOS = "",
    [string]$GOARCH = ""
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $GOOS) { $GOOS = (& go env GOOS).Trim() }
if (-not $GOARCH) { $GOARCH = (& go env GOARCH).Trim() }
$bin = Join-Path $root (Join-Path "bin" "$GOOS-$GOARCH")
New-Item -ItemType Directory -Force -Path $bin | Out-Null
$suffix = if ($GOOS -eq "windows") { ".exe" } else { "" }
$env:CGO_ENABLED = "0"
$env:GOOS = $GOOS
$env:GOARCH = $GOARCH
# The product version comes from the git tag (leading "v" stripped).
$version = ""
try {
    $version = (& git -C $root describe --tags --always 2>$null).Trim()
    if ($LASTEXITCODE -eq 0 -and $version.StartsWith("v")) { $version = $version.Substring(1) }
} catch { $version = "" }
foreach ($name in @("lan-mouse-core","lan-mouse-daemon","lan-mouse-gui","lan-mouse")) {
    $buildArgs = @("build")
    $flags = @()
    if ($name -eq "lan-mouse-gui" -and $GOOS -eq "windows") {
        # GUI subsystem: no console window when the desktop app starts.
        $flags += "-H=windowsgui"
    }
    if ($version) {
        $flags += "-X github.com/lan-mouse/lan-mouse/internal/version.Version=$version"
    }
    if ($flags.Count -gt 0) {
        $buildArgs += @("-ldflags", ($flags -join " "))
    }
    $buildArgs += @("-o", (Join-Path $bin ($name + $suffix)), "./cmd/$name")
    & go @buildArgs
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $name" }
}
Write-Host "Built $GOOS/$GOARCH binaries in $bin (version $version)"
