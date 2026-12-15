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
foreach ($name in @("lan-mouse-core","lan-mouse-daemon","lan-mouse-gui","lan-mouse")) {
    $buildArgs = @("build")
    if ($name -eq "lan-mouse-gui" -and $GOOS -eq "windows") {
        # GUI subsystem: no console window when the desktop app starts.
        $buildArgs += @("-ldflags", "-H=windowsgui")
    }
    $buildArgs += @("-o", (Join-Path $bin ($name + $suffix)), "./cmd/$name")
    & go @buildArgs
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $name" }
}
Write-Host "Built $GOOS/$GOARCH binaries in $bin"
