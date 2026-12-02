#!/usr/bin/env bash
# gitc 一键安装（Linux / macOS）
# 用法：curl -fsSL https://raw.githubusercontent.com/ssk-wh/gitc/master/install.sh | bash
set -euo pipefail

REPO="${GITC_REPO:-ssk-wh/gitc}"
BIN_DIR="${GITC_INSTALL_DIR:-$HOME/.local/bin}"
MIRROR="${GITC_MIRROR:-https://gh-proxy.com/}"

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

install_desktop_entry() {
  # Linux 桌面启动器：应用图标 + .desktop 文件（macOS 不适用）
  [ "$os" = linux ] || return 0
  local data="${XDG_DATA_HOME:-$HOME/.local/share}"
  local icon_dir="$data/icons/hicolor/scalable/apps"
  local app_dir="$data/applications"
  mkdir -p "$icon_dir" "$app_dir"
  cat > "$icon_dir/gitc.svg" <<'GITC_ICON_SVG'
<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256" viewBox="0 0 256 256">
  <rect width="256" height="256" rx="56" fill="#0b100d"/>
  <rect x="2" y="2" width="252" height="252" rx="54" fill="none" stroke="#22322a" stroke-width="4"/>
  <g shape-rendering="crispEdges">
    <rect x="14" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="24" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="34" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="44" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="54" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="64" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="14" y="114" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="24" y="114" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="14" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="24" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="44" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="54" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="64" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="14" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="24" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="54" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="64" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="14" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="24" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="34" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="44" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="54" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="64" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="84" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="94" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="84" y="114" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="94" y="114" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="84" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="94" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="84" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="94" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="84" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="94" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="114" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="124" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="134" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="144" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="154" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="164" y="104" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="134" y="114" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="144" y="114" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="134" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="144" y="124" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="134" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="144" y="134" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="134" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="144" y="144" width="8" height="8" rx="1" fill="#edf3ec"/>
    <rect x="184" y="104" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="194" y="104" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="204" y="104" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="214" y="104" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="224" y="104" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="234" y="104" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="184" y="114" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="194" y="114" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="184" y="124" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="194" y="124" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="184" y="134" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="194" y="134" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="184" y="144" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="194" y="144" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="204" y="144" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="214" y="144" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="224" y="144" width="8" height="8" rx="1" fill="#ec9a64"/>
    <rect x="234" y="144" width="8" height="8" rx="1" fill="#ec9a64"/>
  </g>
</svg>
GITC_ICON_SVG
  cat > "$app_dir/gitc.desktop" <<GITC_DESKTOP
[Desktop Entry]
Type=Application
Version=1.0
Name=gitc
GenericName=Git Workspace
GenericName[zh_CN]=Git 工作台
Comment=Fast terminal Git workspace
Comment[zh_CN]=终端里的 Git 工作台
Exec="$BIN_DIR/gitc"
TryExec=$BIN_DIR/gitc
Icon=gitc
Terminal=true
Categories=Development;RevisionControl;
Keywords=git;repository;commit;branch;terminal;
StartupNotify=false
GITC_DESKTOP
  chmod 0644 "$app_dir/gitc.desktop" "$icon_dir/gitc.svg"
  command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$app_dir" >/dev/null 2>&1 || true
  command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q "$data/icons/hicolor" >/dev/null 2>&1 || true
  say "已安装桌面图标与启动器: $app_dir/gitc.desktop"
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
  install_desktop_entry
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
  name="gitc-${os}-${arch}"
  base="https://github.com/$REPO/releases/download/$tag"
  say "下载 $name ($tag)…"
  if download "$base/$name" "$tmp/$name"; then
    if download "$base/SHA256SUMS" "$tmp/SHA256SUMS"; then
      ( cd "$tmp"
        if command -v sha256sum >/dev/null 2>&1; then
          grep " $name\$" SHA256SUMS | sha256sum -c -
        else
          grep " $name\$" SHA256SUMS | shasum -a 256 -c -
        fi )
    fi
    install_binary "$tmp/$name"
    exit 0
  fi
  die "release 下载失败。可设置 GITC_VERSION 指定版本，或设置 GITC_MIRROR 使用镜像后重试"
fi
