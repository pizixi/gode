[CmdletBinding(DefaultParameterSetName = 'Remembered')]
param(
    [Parameter(ParameterSetName = 'Demo')][switch]$Demo,
    [Parameter(ParameterSetName = 'Real')][switch]$Real
)

$ErrorActionPreference = 'Stop'
if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
    throw '此脚本只用于 Windows；macOS 请运行 scripts/dev.sh。'
}

$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
. (Join-Path $PSScriptRoot 'conpty.ps1')
$devDir = Join-Path $repo 'target\dev'
$exe = Join-Path $devDir 'gode Dev.exe'
$buildDir = Join-Path $repo 'target\dev-build'
New-Item -ItemType Directory -Path $devDir -Force | Out-Null

$previousGOOS = $env:GOOS
$previousGOARCH = $env:GOARCH
$previousCGO = $env:CGO_ENABLED
$previousGOFLAGS = $env:GOFLAGS
Remove-Item Env:GOROOT -ErrorAction SilentlyContinue
$env:GOOS = 'windows'
$env:CGO_ENABLED = '0'
Push-Location (Join-Path $repo 'mygo')
try {
    $hostArch = go env GOHOSTARCH
    if ($LASTEXITCODE -ne 0 -or $hostArch -notin 'amd64', 'arm64') {
        throw '需要 x64 或 ARM64 版 Go 工具链。'
    }
    $env:GOARCH = $hostArch
    Initialize-GodeConPTY -Repository $repo -Arch $hostArch
    $nextExe = Join-Path $buildDir "windows-$hostArch\gode.exe"
    go tool mygo build -platform "windows/$hostArch" -debug -skip-installer -o $buildDir
    if ($LASTEXITCODE -ne 0) { throw '编译失败，旧开发版仍在运行。' }
    if (!(Test-Path -LiteralPath $nextExe -PathType Leaf)) { throw '没有生成开发版可执行文件。' }
} finally {
    Pop-Location
    $env:GOOS = $previousGOOS
    $env:GOARCH = $previousGOARCH
    $env:CGO_ENABLED = $previousCGO
    $env:GOFLAGS = $previousGOFLAGS
}

foreach ($instance in (Get-Process -Name 'gode Dev' -ErrorAction SilentlyContinue)) {
    if ($instance.Path -ne $exe) { continue }
    if ($instance.CloseMainWindow() -and $instance.WaitForExit(3000)) { continue }
    if (!$instance.HasExited) {
        Stop-Process -InputObject $instance -Force
        if (!$instance.WaitForExit(5000)) { throw '旧开发版未退出，请关闭后重试。' }
    }
}
Move-Item -LiteralPath $nextExe -Destination $exe -Force

$launch = @{ FilePath = $exe; WorkingDirectory = $repo; PassThru = $true }
if ($Demo) { $launch.ArgumentList = '--demo' }
if ($Real) { $launch.ArgumentList = '--real' }
$previousDev = $env:GODE_DEV
$env:GODE_DEV = '1'
try {
    $process = Start-Process @launch
    Write-Host "开发版已启动 (PID $($process.Id))"
} finally {
    $env:GODE_DEV = $previousDev
}
