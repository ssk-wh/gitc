#!/usr/bin/env bash
# 生成 Linux .deb 安装包（需要 dpkg-deb）
# 用法: package-deb.sh <gitc 二进制> <amd64|arm64> <版本，如 v1.2.10> <输出目录>
set -euo pipefail

BIN="${1:?用法: package-deb.sh <binary> <arch> <version> <outdir>}"
ARCH="${2:?缺少架构}"
TAG="${3:?缺少版本}"
OUT="${4:?缺少输出目录}"
VER="${TAG#v}"

command -v dpkg-deb >/dev/null 2>&1 || {
  echo "未找到 dpkg-deb：请在 Debian/Ubuntu 上运行（CI 的 ubuntu runner 自带）" >&2
  exit 1
}

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
PKG="$WORK/gitc_${VER}_${ARCH}"
mkdir -p "$PKG/DEBIAN" "$PKG/usr/bin"
install -m 0755 "$BIN" "$PKG/usr/bin/gitc"

cat > "$PKG/DEBIAN/control" <<EOF
Package: gitc
Version: ${VER}
Architecture: ${ARCH}
Maintainer: ssk-wh <ssk-wh@users.noreply.github.com>
Section: utils
Priority: optional
Depends: git (>= 2.20)
Homepage: https://github.com/ssk-wh/gitc
Description: terminal Git workspace
 A fast, keyboard-and-mouse Git workspace for the terminal:
 commit graph, worktrees, diffs, command log and themes.
EOF

mkdir -p "$OUT"
dpkg-deb --root-owner-group --build "$PKG" "$OUT/gitc-${TAG}-linux-${ARCH}.deb" >/dev/null
echo "已生成: $OUT/gitc-${TAG}-linux-${ARCH}.deb"
