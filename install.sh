#!/bin/sh
# Installs the latest lx release for the current platform (macOS/Linux,
# amd64/arm64) and updates an existing installation in place.
#
# Usage:
#   curl -LsSf https://raw.githubusercontent.com/anga83/lx/main/install.sh | sh
#
# Environment overrides:
#   LX_VERSION      install a specific release tag, e.g. v1.4.4 (default: latest)
#   LX_INSTALL_DIR  install into this directory (default: see below)
#
# An existing lx found on PATH is updated in place when its directory is
# writable. Otherwise the first writable candidate is used: /usr/local/bin,
# /opt/homebrew/bin, or ~/.local/bin (created when missing).

set -u

REPO="anga83/lx"
BIN_NAME="lx"

log()  { printf '%s\n' "lx install: $*"; }
note() { printf '%s\n' "lx install: $*" >&2; }
fail() { printf '%s\n' "lx install: $*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v tar  >/dev/null 2>&1 || fail "tar is required"

# --- detect platform ---------------------------------------------------------
os_name=$(uname -s)
arch_name=$(uname -m)
case "$os_name" in
  Darwin) os_name="darwin" ;;
  Linux)  os_name="linux" ;;
  MINGW*|MSYS*|CYGWIN*)
    fail "Windows is not supported by this script; download lx_<version>_windows_<arch>.zip from https://github.com/$REPO/releases/latest" ;;
  *)
    fail "unsupported operating system: $os_name (download a build from https://github.com/$REPO/releases/latest)" ;;
esac
case "$arch_name" in
  x86_64|amd64)  arch_name="amd64" ;;
  arm64|aarch64) arch_name="arm64" ;;
  *)
    fail "unsupported architecture: $arch_name (download a build from https://github.com/$REPO/releases/latest)" ;;
esac

# --- resolve target version ----------------------------------------------------
if [ -n "${LX_VERSION:-}" ]; then
  version=${LX_VERSION#v}
else
  log "looking up the latest release..."
  release_url=$(curl -fsSL -o /dev/null -w '%{url_effective}' \
    "https://github.com/$REPO/releases/latest") \
    || fail "could not determine the latest release (network error?)"
  case "$release_url" in
    */tag/*) version=${release_url##*/tag/} ;;
    *) fail "could not determine the latest release from $release_url" ;;
  esac
  version=${version#v}
fi
[ -n "$version" ] || fail "could not determine the release version"
case "$version" in
  *[!0-9.]*) fail "invalid version: $version" ;;
esac

# --- find an existing installation (first PATH entry that ships lx) -------------
existing_dir=""
old_IFS=$IFS
IFS=:
set -f
for dir in $PATH; do
  if [ -x "$dir/$BIN_NAME" ]; then
    existing_dir=$dir
    break
  fi
done
set +f
IFS=$old_IFS

existing_version=""
if [ -n "$existing_dir" ]; then
  existing_version=$("$existing_dir/$BIN_NAME" --version 2>/dev/null | head -n 1 || true)
  existing_version=${existing_version#"$BIN_NAME" v}
fi

# --- choose the install directory ----------------------------------------------
install_dir=${LX_INSTALL_DIR:-}
if [ -n "$install_dir" ]; then
  mkdir -p "$install_dir" || fail "cannot create $install_dir"
  [ -w "$install_dir" ] || fail "$install_dir is not writable by $(id -un)"
elif [ -n "$existing_dir" ] && [ -w "$existing_dir" ]; then
  install_dir=$existing_dir
elif [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
  install_dir=/usr/local/bin
elif [ -d /opt/homebrew/bin ] && [ -w /opt/homebrew/bin ]; then
  install_dir=/opt/homebrew/bin
else
  install_dir=$HOME/.local/bin
  mkdir -p "$install_dir" || fail "cannot create $install_dir"
fi

if [ -n "$existing_dir" ] && [ "$existing_dir" = "$install_dir" ] && [ "$existing_version" = "$version" ]; then
  log "lx v$version is already installed at $install_dir/$BIN_NAME; nothing to do."
  exit 0
fi

if [ -n "$existing_dir" ] && [ "$existing_version" != "$version" ]; then
  log "updating lx${existing_version:+ v$existing_version} to v$version in $install_dir..."
else
  log "installing lx v$version ($os_name/$arch_name) to $install_dir..."
fi

# --- download and verify --------------------------------------------------------
asset="lx_${version}_${os_name}_${arch_name}.tar.gz"
base_url="https://github.com/$REPO/releases/download/v$version"
tmp_dir=$(mktemp -d) || fail "cannot create a temporary directory"
trap 'rm -rf "$tmp_dir"' EXIT
trap 'rm -rf "$tmp_dir"; exit 130' INT TERM

curl -fsSL -o "$tmp_dir/$asset" "$base_url/$asset" \
  || fail "download failed: $base_url/$asset"
[ -s "$tmp_dir/$asset" ] || fail "downloaded archive is empty: $asset"
curl -fsSL -o "$tmp_dir/$asset.sha256" "$base_url/$asset.sha256" \
  || fail "download failed: $base_url/$asset.sha256"

# The checksum files are plain sha256sum output; compare hashes directly so
# the referenced file name inside does not matter.
expected_hash=$(cut -d' ' -f1 "$tmp_dir/$asset.sha256")
[ -n "$expected_hash" ] || fail "could not read the checksum for $asset"

if command -v sha256sum >/dev/null 2>&1; then
  actual_hash=$(sha256sum "$tmp_dir/$asset" | cut -d' ' -f1)
elif command -v shasum >/dev/null 2>&1; then
  actual_hash=$(shasum -a 256 "$tmp_dir/$asset" | cut -d' ' -f1)
else
  fail "neither sha256sum nor shasum is available to verify the download"
fi
[ "$actual_hash" = "$expected_hash" ] \
  || fail "checksum verification failed for $asset"

tar -xzf "$tmp_dir/$asset" -C "$tmp_dir" || fail "could not extract $asset"
extracted="$tmp_dir/lx_${version}_${os_name}_${arch_name}"
[ -f "$extracted" ] || fail "archive did not contain the expected binary"
chmod 755 "$extracted"
mv -f "$extracted" "$install_dir/$BIN_NAME" \
  || fail "could not write $install_dir/$BIN_NAME"

log "installed lx v$version to $install_dir/$BIN_NAME"
"$install_dir/$BIN_NAME" --version >/dev/null 2>&1 \
  && log "$("$install_dir/$BIN_NAME" --version) is ready" || true

case ":$PATH:" in
  *":$install_dir:"*) ;;
  *) log "note: $install_dir is not on your PATH; add it to run lx" ;;
esac
if [ -n "$existing_dir" ] && [ "$existing_dir" != "$install_dir" ]; then
  note "the previous lx ${existing_version:+v$existing_version} at $existing_dir/$BIN_NAME comes first on PATH and was not touched;"
  note "remove it or make its directory writable, otherwise the old version stays active."
fi
