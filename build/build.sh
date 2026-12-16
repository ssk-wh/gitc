#!/usr/bin/env bash
# 构建 gitc（macOS / Linux；可选交叉编译）
set -euo pipefail
# 未在 PATH 中时回退常见安装位置
if ! command -v go >/dev/null 2>&1; then
  for c in /usr/local/go/bin /usr/lib/go/bin /opt/go/bin /d/tools/go/bin; do
    if [ -x "$c/go" ]; then export PATH="$c:$PATH"; break; fi
  done
fi
command -v go >/dev/null 2>&1 || { echo "未找到 go，请安装 Go 1.22+" >&2; exit 1; }
root="$(cd "$(dirname "$0")/.." && pwd)"
out="$root/dist"
mkdir -p "$out"
cd "$root"
export CGO_ENABLED=0
# 体积精简：使用 Go 1.27 的 json v1 实现并省略 HTTP/2（更新下载走 HTTP/1.1 即可），约减小 0.8MB
export GOEXPERIMENT=nojsonv2
ver="$(git describe --tags --abbrev=0 2>/dev/null || true)"
[ -n "$ver" ] || ver="dev"

# 可选：找到 UPX 时压缩产物（macOS 暂不压缩，避免破坏代码签名）
upx_bin=""
if [ -n "${UPX:-}" ] && [ -x "${UPX}" ]; then
  upx_bin="$UPX"
elif command -v upx >/dev/null 2>&1; then
  upx_bin="$(command -v upx)"
fi

pack() {
  local target="$1" goos="$2"
  if [ "$goos" = "darwin" ]; then
    return 0
  fi
  if [ -n "$upx_bin" ]; then
    "$upx_bin" --best --quiet "$target"
  else
    echo "提示: 未找到 upx，跳过压缩（安装 UPX 后可减至约 3 MB）" >&2
  fi
}

build() {
  local goos="$1" goarch="$2" name="gitc"
  [ "$goos" = "windows" ] && name="gitc.exe"
  local target="$out/gitc-$goos-$goarch/$name"
  GOOS="$goos" GOARCH="$goarch" go build -tags nethttpomithttp2 -trimpath -ldflags "-s -w -X main.version=$ver" -o "$target" .
  pack "$target" "$goos"
  echo "构建完成: $target"
}

if [ "${1:-}" = "all" ]; then
  build windows amd64
  build darwin amd64
  build darwin arm64
  build linux amd64
  build linux arm64
else
  target="$out/gitc"
  go build -tags nethttpomithttp2 -trimpath -ldflags "-s -w -X main.version=$ver" -o "$target" .
  pack "$target" "$(go env GOOS)"
  echo "构建完成: $target"
fi
