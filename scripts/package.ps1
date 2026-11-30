[CmdletBinding()]
param(
    [ValidateSet('amd64', 'arm64')][string]$Arch,
    [switch]$SkipInstaller,
    [switch]$BinaryOnly
)

$ErrorActionPreference = 'Stop'
if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
    throw '此脚本只用于 Windows；macOS 请运行 scripts/package.sh。'
}

$repo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
. (Join-Path $PSScriptRoot 'conpty.ps1')
$outputDir = Join-Path $repo $(if ($BinaryOnly) { 'target\build' } else { 'dist' })
$module = Join-Path $repo 'mygo'
$source = Get-Content -LiteralPath (Join-Path $module 'main.go') -Raw -Encoding UTF8
$version = [regex]::Match($source, '(?m)^var version = "(\d+\.\d+\.\d+)(?:-mygo)?"\r?$').Groups[1].Value
$config = Get-Content -LiteralPath (Join-Path $module 'mygo.json') -Raw -Encoding UTF8 | ConvertFrom-Json
if (!$version -or $config.version -cne $version) {
    throw '请先同步 mygo/main.go 与 mygo/mygo.json 的版本号。'
}

$previousGOOS = $env:GOOS
$previousGOARCH = $env:GOARCH
$previousCGO = $env:CGO_ENABLED
$previousGOFLAGS = $env:GOFLAGS
$previousFlags = $env:MYGO_LDFLAGS
Remove-Item Env:GOROOT -ErrorAction SilentlyContinue
Push-Location $module
try {
    $hostArch = go env GOHOSTARCH
    if ($LASTEXITCODE -ne 0 -or $hostArch -notin 'amd64', 'arm64') {
        throw '需要 x64 或 ARM64 版 Go 工具链。'
    }
    if (!$Arch) { $Arch = $hostArch }
    $Arch = $Arch.ToLowerInvariant()
    $env:GOOS = 'windows'
    $env:GOARCH = $hostArch
    $env:CGO_ENABLED = '0'
    $env:MYGO_LDFLAGS = "-X main.version=$version"
    Initialize-GodeConPTY -Repository $repo -Arch $Arch
    $buildArgs = @('build', '-platform', "windows/$Arch", '-o', $outputDir)
    if ($SkipInstaller -or $BinaryOnly) { $buildArgs += '-skip-installer' }
    go tool mygo @buildArgs
    if ($LASTEXITCODE -ne 0) { throw 'Windows 打包失败，请查看上方输出。' }

    $output = Join-Path $outputDir "windows-$Arch"
    if (!(Test-Path -LiteralPath (Join-Path $output 'gode.exe') -PathType Leaf)) {
        throw '未生成 gode.exe。'
    }
    if ($BinaryOnly) { return }

    $installer = "gode-setup-$version-$Arch.exe"
    if (!$SkipInstaller -and !(Test-Path -LiteralPath (Join-Path $output $installer) -PathType Leaf)) {
        throw "未生成 Windows 安装包 $installer。"
    }
    $files = Get-ChildItem -LiteralPath $output | Where-Object { $_.Name -notin $installer, '.mygo-files' }
    $archive = Join-Path $output "gode-$version-windows-$Arch.zip"
    Compress-Archive -LiteralPath $files.FullName -DestinationPath $archive -Force
    Write-Host "已生成免安装包：$archive"
} finally {
    Pop-Location
    $env:GOOS = $previousGOOS
    $env:GOARCH = $previousGOARCH
    $env:CGO_ENABLED = $previousCGO
    $env:GOFLAGS = $previousGOFLAGS
    $env:MYGO_LDFLAGS = $previousFlags
}
