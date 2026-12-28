#!/usr/bin/env bash
# gitc 一键安装（Linux / macOS）
# 用法：curl -fsSL https://ssk-wh.github.io/gitc/install | bash
set -euo pipefail

REPO="${GITC_REPO:-ssk-wh/gitc}"
BIN_DIR="${GITC_INSTALL_DIR:-$HOME/.local/bin}"
# 默认只直连 GitHub；仅当用户显式设置 GITC_MIRROR 时才允许在直连失败后尝试镜像。
MIRROR="${GITC_MIRROR:-}"

say() { printf '%s\n' "$*"; }
die() { printf '错误: %s\n' "$*" >&2; exit 1; }

case "$(uname -s)" in
  Linux*)  os=linux ;;
  Darwin*) os=darwin ;;
  *) die "不支持的系统: $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) die "不支持的架构: $(uname -m)" ;;
esac

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

download() { # url dest
  if curl -fL --retry 2 --max-time 300 -o "$2" "$1" 2>/dev/null; then
    return 0
  fi
  if [ -z "$MIRROR" ]; then
    return 1
  fi
  say "直连失败，尝试镜像下载…"
  curl -fL --retry 2 --max-time 300 -o "$2" "${MIRROR}${1}"
}

latest_tag() {
  local u rel
  u="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" 2>/dev/null || true)"
  case "$u" in
    */releases/tag/*) printf '%s' "${u##*/}"; return 0 ;;
  esac
  rel="$(curl -fsSL -H 'User-Agent: gitc-installer' "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null || true)"
  printf '%s' "$rel" | grep -o '"tag_name"[[:space:]]*:[[:space:]]*"[^"]*"' | head -1 | sed 's/.*"\([^"]*\)"$/\1/'
}

install_binary() {
  mkdir -p "$BIN_DIR"
  install -m 0755 "$1" "$BIN_DIR/gitc"
  if [ -z "${GITC_INSTALL_DIR:-}" ]; then
    case ":$PATH:" in
      *":$BIN_DIR:"*) ;;
      *)
        local rc
        for rc in "$HOME/.bashrc" "$HOME/.zshrc" "$HOME/.profile"; do
          [ -f "$rc" ] || continue
          if ! grep -qF "gitc installer" "$rc"; then
            printf '\n# gitc installer\nexport PATH="%s:$PATH"\n' "$BIN_DIR" >> "$rc"
          fi
        done
        say "已将 $BIN_DIR 加入 PATH（重新打开终端或 source 对应 rc 文件后生效）"
        ;;
    esac
  fi
  say "已安装: $BIN_DIR/gitc"
  "$BIN_DIR/gitc" --version || true
}

tag="${GITC_VERSION:-}"
if [ -z "$tag" ]; then
  say "查询最新 release…"
  tag="$(latest_tag || true)"
fi

if [ -z "$tag" ]; then
  die "无法获取最新 release 版本号；可设置 GITC_VERSION 为某个 release tag 后重试"
fi
if [ -n "$tag" ]; then
  case "$os" in
    linux) pkg="gitc-${tag}-linux-${arch}.deb" ;;
    darwin) pkg="gitc-${tag}-darwin-${arch}.pkg" ;;
  esac
  base="https://github.com/$REPO/releases/download/$tag"
  say "下载 $pkg ($tag)…"
  if download "$base/$pkg" "$tmp/$pkg"; then
    if ! download "$base/SHA256SUMS" "$tmp/SHA256SUMS"; then
      die "下载 SHA256SUMS 失败，无法校验安装包；该版本发布可能尚未完成，请稍后重试（或设定 GITC_VERSION 指定已发布的版本）"
    fi
    if ! grep -q " $pkg\$" "$tmp/SHA256SUMS"; then
      die "SHA256SUMS 中缺少 $pkg，无法校验安装包"
    fi
    ( cd "$tmp"
      if command -v sha256sum >/dev/null 2>&1; then
        grep " $pkg\$" SHA256SUMS | sha256sum -c -
      else
        grep " $pkg\$" SHA256SUMS | shasum -a 256 -c -
      fi ) || die "SHA256 校验失败"
    root="$tmp/root"
    mkdir -p "$root"
    case "$os" in
      linux)
        command -v dpkg-deb >/dev/null 2>&1 || die "需要 dpkg-deb 解压 deb 安装包（Debian/Ubuntu/UOS 自带）"
        dpkg-deb -x "$tmp/$pkg" "$root" >/dev/null
        bin="$root/usr/bin/gitc"
        ;;
      darwin)
        command -v pkgutil >/dev/null 2>&1 || die "需要 pkgutil 解压 pkg 安装包"
        pkgutil --expand-full "$tmp/$pkg" "$root"
        bin="$(find "$root" -type f -name gitc | head -1)"
        ;;
    esac
    [ -n "$bin" ] && [ -f "$bin" ] || die "安装包中未找到 gitc 二进制"
    install_binary "$bin"
    exit 0
  fi
  die "release 下载失败（默认仅直连 GitHub）。可设置 GITC_VERSION 指定版本；如确需镜像，请显式设置 GITC_MIRROR 后重试。警告：第三方镜像非可信来源，可能篡改下载内容，请自行确认其安全性并自行承担风险"
fi
