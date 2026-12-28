#!/bin/sh
set -eu

REPO="Vladislavbro/vpntime"
BASE_URL="https://github.com/${REPO}/releases/latest/download"

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT INT TERM

sha256_file() {
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  elif command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    echo "Error: neither shasum nor sha256sum found." >&2
    exit 1
  fi
}

verify_checksum() {
  file_path="$1"
  asset_name="$2"
  checksums_path="$3"

  expected="$(awk -v name="$asset_name" '$2 == name || $2 == "*" name {print $1; exit}' "$checksums_path")"
  if [ -z "$expected" ]; then
    echo "Error: checksum entry for ${asset_name} not found." >&2
    exit 1
  fi
  actual="$(sha256_file "$file_path")"
  if [ "$actual" != "$expected" ]; then
    echo "Error: SHA-256 mismatch for ${asset_name}." >&2
    echo "  expected: ${expected}" >&2
    echo "  actual:   ${actual}" >&2
    exit 1
  fi
}

OS="$(uname -s)"
ARCH="$(uname -m)"

echo "Downloading checksums..."
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt"

case "$OS" in
  Darwin)
    ASSET="VPN-Time-Sync-macos-universal.zip"
    echo "Downloading ${ASSET}..."
    curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}"
    verify_checksum "${TMP_DIR}/${ASSET}" "$ASSET" "${TMP_DIR}/checksums.txt"

    mkdir -p "${TMP_DIR}/extracted"
    ditto -x -k "${TMP_DIR}/${ASSET}" "${TMP_DIR}/extracted"

    if [ -w "/Applications" ]; then
      INSTALL_DIR="/Applications"
    else
      INSTALL_DIR="${HOME}/Applications"
      mkdir -p "$INSTALL_DIR"
    fi

    DEST_APP="${INSTALL_DIR}/VPN Time Sync.app"
    rm -rf "$DEST_APP"
    mv "${TMP_DIR}/extracted/VPN Time Sync.app" "$DEST_APP"
    xattr -cr "$DEST_APP" 2>/dev/null || true

    echo ""
    echo "Installed: ${DEST_APP}"
    echo "Launch it from Applications or run:"
    echo "  open \"${DEST_APP}\""
    ;;

  Linux)
    case "$ARCH" in
      x86_64|amd64) GOARCH="amd64" ;;
      aarch64|arm64) GOARCH="arm64" ;;
      *)
        echo "Unsupported Linux architecture: ${ARCH}" >&2
        exit 1
        ;;
    esac

    ASSET="vpntime-linux-${GOARCH}.tar.gz"
    echo "Downloading ${ASSET}..."
    curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}"
    verify_checksum "${TMP_DIR}/${ASSET}" "$ASSET" "${TMP_DIR}/checksums.txt"

    tar -xzf "${TMP_DIR}/${ASSET}" -C "${TMP_DIR}"
    INSTALL_DIR="${HOME}/.local/bin"
    mkdir -p "$INSTALL_DIR"
    install -m 755 "${TMP_DIR}/vpntime" "${INSTALL_DIR}/vpntime"

    echo ""
    echo "Installed: ${INSTALL_DIR}/vpntime"
    case ":${PATH}:" in
      *":${INSTALL_DIR}:"*) ;;
      *)
        echo "Note: add ${INSTALL_DIR} to your PATH to run 'vpntime' directly."
        ;;
    esac
    ;;

  *)
    echo "Unsupported OS: ${OS}. For Windows use install.ps1 in PowerShell." >&2
    exit 1
    ;;
esac
