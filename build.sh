#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
rm -rf dist
mkdir -p dist

VERSION="${VERSION:-1.1.4}"
LDFLAGS="-s -w -X main.appVersion=${VERSION}"

echo "Building macOS arm64 (native WKWebView)..."
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -ldflags="${LDFLAGS}" -o dist/vpntime-macos-arm64 .

echo "Building macOS amd64 (native WKWebView)..."
if CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 CC="clang -arch x86_64" go build -ldflags="${LDFLAGS}" -o dist/vpntime-macos-amd64 . 2>/dev/null; then
  HAS_UNIVERSAL=1
else
  echo "Cross-arch CGO unavailable, falling back to CGO_ENABLED=0 for macOS amd64..."
  CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags="${LDFLAGS}" -o dist/vpntime-macos-amd64 .
  HAS_UNIVERSAL=0
fi

echo "Packaging macOS app bundle..."
APP_DIR="dist/VPN Time Sync.app"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"
if [ -f "assets/AppIcon.icns" ]; then
  cp assets/AppIcon.icns "${APP_DIR}/Contents/Resources/AppIcon.icns"
fi
if [ "$HAS_UNIVERSAL" -eq 1 ] && command -v lipo >/dev/null 2>&1; then
  lipo -create dist/vpntime-macos-arm64 dist/vpntime-macos-amd64 -output "${APP_DIR}/Contents/MacOS/vpn-tz-sync"
else
  cp dist/vpntime-macos-arm64 "${APP_DIR}/Contents/MacOS/vpn-tz-sync"
fi
chmod +x "${APP_DIR}/Contents/MacOS/vpn-tz-sync"

cat > "${APP_DIR}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>VPN Time Sync</string>
  <key>CFBundleDisplayName</key>
  <string>VPN Time Sync</string>
  <key>CFBundleIdentifier</key>
  <string>local.vpntzsync.app</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleExecutable</key>
  <string>vpn-tz-sync</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>LSUIElement</key>
  <false/>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>NSAppTransportSecurity</key>
  <dict>
    <key>NSAllowsLocalNetworking</key>
    <true/>
  </dict>
</dict>
</plist>
EOF

echo "Signing macOS app bundle..."
codesign --force --deep --sign - --identifier local.vpntzsync.app "${APP_DIR}"
xattr -cr "${APP_DIR}" || true

if command -v ditto >/dev/null 2>&1; then
  ditto -c -k --sequesterRsrc --keepParent "${APP_DIR}" dist/VPN-Time-Sync-macos-universal.zip
fi

echo "Building Windows amd64..."
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="${LDFLAGS} -H=windowsgui" -o dist/vpntime-windows-amd64.exe .

if command -v osslsigncode >/dev/null 2>&1; then
  echo "Signing Windows executable (self-signed Authenticode)..."
  CERT_DIR="${WIN_SIGN_CERT_DIR:-.certs}"
  CERT_FILE="${WIN_SIGN_CERT:-${CERT_DIR}/codesign.crt}"
  KEY_FILE="${WIN_SIGN_KEY:-${CERT_DIR}/codesign.key}"
  mkdir -p "${CERT_DIR}"
  if [ ! -f "${CERT_FILE}" ] || [ ! -f "${KEY_FILE}" ]; then
    echo "Generating self-signed Windows Code Signing certificate in ${CERT_DIR}..."
    openssl req -x509 -newkey rsa:2048 -nodes \
      -keyout "${KEY_FILE}" -out "${CERT_FILE}" -days 3650 \
      -subj "/CN=VPN Time Sync/O=VPN Time Sync" \
      -addext "basicConstraints=critical,CA:FALSE" \
      -addext "keyUsage=critical,digitalSignature" \
      -addext "extendedKeyUsage=critical,codeSigning"
    chmod 600 "${KEY_FILE}"
  fi
  UNSIGNED_EXE="dist/vpntime-windows-amd64.unsigned.exe"
  mv dist/vpntime-windows-amd64.exe "${UNSIGNED_EXE}"
  if ! osslsigncode sign \
    -certs "${CERT_FILE}" -key "${KEY_FILE}" \
    -n "VPN Time Sync" -h sha256 \
    -ts http://timestamp.digicert.com \
    -in "${UNSIGNED_EXE}" -out dist/vpntime-windows-amd64.exe 2>/dev/null; then
    echo "Timestamp server unreachable, signing without timestamp..."
    osslsigncode sign \
      -certs "${CERT_FILE}" -key "${KEY_FILE}" \
      -n "VPN Time Sync" -h sha256 \
      -in "${UNSIGNED_EXE}" -out dist/vpntime-windows-amd64.exe
  fi
  rm -f "${UNSIGNED_EXE}"
else
  echo "WARNING: osslsigncode not found, skipping Windows signing (install with: brew install osslsigncode)"
fi

echo "Building Linux amd64 & arm64..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="${LDFLAGS}" -o dist/vpntime-linux-amd64 .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="${LDFLAGS}" -o dist/vpntime-linux-arm64 .

echo "Done. Built artifacts:"
ls -lh dist
