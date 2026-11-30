function Initialize-GodeConPTY {
    param(
        [Parameter(Mandatory)][string]$Repository,
        [Parameter(Mandatory)][ValidateSet('amd64', 'arm64')][string]$Arch
    )
    $id = 'microsoft.windows.console.conpty'
    $feed = 'https://api.nuget.org/v3-flatcontainer'
    $index = Invoke-RestMethod -Uri "$feed/$id/index.json" -UseBasicParsing -TimeoutSec 15
    $versions = $index.versions | Where-Object { $_ -match '^\d+\.\d+\.\d+(?:-preview)?$' } |
        Sort-Object -Property @{ Expression = { [version]($_ -replace '-preview$', '') } }, @{ Expression = { $_ -notlike '*-preview' } } -Descending
    $version = $null
    foreach ($candidate in $versions) {
        $registration = Invoke-RestMethod -Uri "https://api.nuget.org/v3/registration5-gz-semver2/$id/$candidate.json" -UseBasicParsing -TimeoutSec 15
        if ($registration.listed) {
            $version = $candidate
            break
        }
    }
    if (!$version) { throw 'NuGet 未提供已上架的微软 ConPTY。' }

    $catalog = [uri]$registration.catalogEntry
    if (!$catalog -or !$catalog.IsAbsoluteUri -or $catalog.Scheme -ne 'https' -or $catalog.Host -ne 'api.nuget.org' -or $catalog.AbsolutePath -notlike "/v3/catalog0/data/*/$id.$version.json") {
        throw 'NuGet 未提供有效的微软 ConPTY 校验信息。'
    }
    $metadata = Invoke-RestMethod -Uri $catalog -UseBasicParsing -TimeoutSec 15
    if ($metadata.id -ne $id -or $metadata.version -ne $version -or $metadata.packageHashAlgorithm -ne 'SHA512' -or !$metadata.packageHash) {
        throw '微软 ConPTY 缺少官方 SHA-512 校验值。'
    }
    $hashBytes = [Convert]::FromBase64String($metadata.packageHash)
    if ($hashBytes.Length -ne 64) { throw '微软 ConPTY 的 SHA-512 校验值无效。' }
    $sha512 = [BitConverter]::ToString($hashBytes).Replace('-', '')
    $cache = Join-Path $Repository 'target\conpty'
    $archive = Join-Path $cache "$version.nupkg"
    if (!(Test-Path -LiteralPath $archive -PathType Leaf) -or (Get-FileHash -LiteralPath $archive -Algorithm SHA512).Hash -cne $sha512) {
        New-Item -ItemType Directory -Path $cache -Force | Out-Null
        $download = "$archive.$PID.download"
        try {
            Write-Host "正在下载微软 ConPTY $version…"
            $url = "$feed/$id/$version/$id.$version.nupkg"
            Invoke-WebRequest -Uri $url -OutFile $download -UseBasicParsing -TimeoutSec 90 -ErrorAction Stop
            if ((Get-FileHash -LiteralPath $download -Algorithm SHA512).Hash -cne $sha512) {
                throw '微软 ConPTY 下载包的 SHA-512 不符。'
            }
            Move-Item -LiteralPath $download -Destination $archive -Force
        } finally {
            if (Test-Path -LiteralPath $download -PathType Leaf) { Remove-Item -LiteralPath $download }
        }
    }

    $nativeArch = if ($Arch -eq 'amd64') { 'x64' } else { 'arm64' }
    $resources = Join-Path $Repository "mygo\internal\term\conpty\$Arch"
    New-Item -ItemType Directory -Path $resources -Force | Out-Null
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [IO.Compression.ZipFile]::OpenRead($archive)
    try {
        $entries = @{
            'conpty.dll' = "runtimes/win-$nativeArch/native/conpty.dll"
            'OpenConsole.exe' = "build/native/runtimes/$nativeArch/OpenConsole.exe"
        }
        foreach ($name in $entries.Keys) {
            $entry = $zip.GetEntry($entries[$name])
            if ($null -eq $entry -or $entry.Length -eq 0) { throw "ConPTY 下载包缺少 $nativeArch 的 $name。" }
            [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $resources $name), $true)
        }
    } finally {
        $zip.Dispose()
    }
    Copy-Item -LiteralPath (Join-Path $Repository 'docs\third-party\conpty-license.txt') -Destination (Join-Path $resources 'LICENSE.txt') -Force
    Set-Content -LiteralPath (Join-Path $resources 'version.txt') -Value $version -Encoding Ascii -NoNewline

    $flags = [string](go env GOFLAGS)
    if ($LASTEXITCODE -ne 0) { throw '无法读取 Go 构建选项。' }
    $tagFlag = '(?<!\S)--?tags=(\S+)'
    $tags = @([regex]::Matches($flags, $tagFlag) | ForEach-Object { $_.Groups[1].Value }) + 'gode_conpty'
    $env:GOFLAGS = ('{0} -tags={1}' -f ($flags -replace $tagFlag, '').Trim(), ($tags -join ',')).Trim()
    Write-Host "内嵌微软 ConPTY $version ($Arch)"
}
