# 构建 gitc（Windows）
chcp.com 65001 > $null
$OutputEncoding = [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'Stop'
# 未在 PATH 中时回退查找常见 Go 安装位置
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    foreach ($c in @("$env:ProgramFiles\Go\bin\go.exe", "D:\tools\go\bin\go.exe")) {
        if (Test-Path $c) { $env:PATH = (Split-Path $c) + ';' + $env:PATH; break }
    }
}
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw '未找到 go，请安装 Go 1.22+ 或将其加入 PATH'
}
$root = Split-Path -Parent $PSScriptRoot
$out = Join-Path $root 'dist'
New-Item -ItemType Directory -Force -Path $out | Out-Null
$env:CGO_ENABLED = '0'
# 体积精简：使用 Go 1.27 的 json v1 实现并省略 HTTP/2（更新下载走 HTTP/1.1 即可），约减小 0.8MB
$env:GOEXPERIMENT = 'nojsonv2'
Push-Location $root
try {
    # 注入版本号，让本地构建也能在启动时检查更新
    $ver = ''
    if (Get-Command git -ErrorAction SilentlyContinue) {
        $ver = (git describe --tags --abbrev=0 2>$null)
    }
    if (-not $ver) { $ver = 'dev' }
    $exe = Join-Path $out 'gitc.exe'
    go build -tags nethttpomithttp2 -trimpath -ldflags "-s -w -X main.version=$ver" -o $exe .
    Write-Host "版本: $ver"
    # 可选：用 UPX 压缩体积（优先 UPX 环境变量，其次 PATH 与常见路径）
    $upx = $env:UPX
    if (-not $upx) {
        $cmd = Get-Command upx -ErrorAction SilentlyContinue
        if ($cmd) { $upx = $cmd.Source }
    }
    if (-not $upx) {
        foreach ($c in @("$env:ProgramFiles\upx\upx.exe", "D:\tools\upx\upx.exe")) {
            if (Test-Path $c) { $upx = $c; break }
        }
    }
    if ($upx -and (Test-Path $upx)) {
        & $upx --best --quiet $exe
        if ($LASTEXITCODE -ne 0) { throw "UPX 压缩失败 (exit $LASTEXITCODE)" }
    } else {
        Write-Host "提示: 未找到 upx，跳过压缩（安装 UPX 后可减至约 3 MB）"
    }
    $size = (Get-Item $exe).Length / 1MB
    Write-Host ("构建完成: {0} ({1:N2} MB)" -f $exe, $size)
} finally {
    Pop-Location
}
