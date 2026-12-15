$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$bin = Join-Path $root "bin"
New-Item -ItemType Directory -Force -Path $bin | Out-Null
$ext = [System.IO.Path]::GetExtension("go.exe")
if ($env:OS -eq "Windows_NT" -or $ext -eq ".exe") { $suffix = ".exe" } else { $suffix = "" }
$goos = (& go env GOOS).Trim()
foreach ($name in @("lan-mouse-core","lan-mouse-daemon","lan-mouse-gui","lan-mouse")) {
    $buildArgs = @("build")
    if ($name -eq "lan-mouse-gui" -and $goos -eq "windows") {
        # GUI subsystem: no console window when the desktop app starts.
        $buildArgs += @("-ldflags", "-H=windowsgui")
    }
    $buildArgs += @("-o", (Join-Path $bin ($name + $suffix)), "./cmd/$name")
    & go @buildArgs
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $name" }
}
Write-Host "Built binaries in $bin"
