#!/bin/sh
set -eu

REPO="brawler2011/gate"
INSTALL_DIR="${GATE_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${GATE_VERSION:-}"

need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "gate install: missing required command: $1" >&2
    exit 1
  fi
}

need curl
need tar

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  linux|darwin) ;;
  *)
    echo "gate install: unsupported OS: $os (download manually from https://github.com/$REPO/releases)" >&2
    exit 1
    ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *)
    echo "gate install: unsupported architecture: $arch" >&2
    exit 1
    ;;
esac

if [ -z "$VERSION" ]; then
  url="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest")"
  VERSION="${url##*/}"
  if [ -z "$VERSION" ] || [ "$VERSION" = "latest" ]; then
    echo "gate install: could not resolve latest release tag" >&2
    exit 1
  fi
fi

ver="${VERSION#v}"
archive="gate_${ver}_${os}_${arch}.tar.gz"
base_url="https://github.com/$REPO/releases/download/${VERSION}"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

curl -fsSL "$base_url/$archive" -o "$tmp/$archive"
curl -fsSL "$base_url/checksums.txt" -o "$tmp/checksums.txt"

expected="$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")"
if [ -z "$expected" ]; then
  echo "gate install: checksum entry not found for $archive" >&2
  exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$tmp/$archive" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "$tmp/$archive" | awk '{ print $1 }')"
else
  echo "gate install: missing sha256sum or shasum" >&2
  exit 1
fi

if [ "$actual" != "$expected" ]; then
  echo "gate install: checksum mismatch for $archive" >&2
  exit 1
fi

tar -xzf "$tmp/$archive" -C "$tmp" gate
mkdir -p "$INSTALL_DIR"
install -m 755 "$tmp/gate" "$INSTALL_DIR/gate"

echo "Installed $("$INSTALL_DIR/gate" version) to $INSTALL_DIR/gate"
case ":${PATH:-}:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "Add $INSTALL_DIR to your PATH to run 'gate' directly." ;;
esac
