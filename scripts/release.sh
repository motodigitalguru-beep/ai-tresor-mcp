#!/bin/sh
# Builds release artifacts into dist/ and updates server.json.
#
#   scripts/release.sh 0.1.0
#
# Produces:
#   dist/ai-tresor-mcp-<v>.mcpb                  MCP Bundle (macOS universal + Windows x64)
#   dist/ai-tresor-mcp_<v>_darwin_universal.tar.gz
#   dist/ai-tresor-mcp_<v>_windows_amd64.zip
#   dist/checksums.txt
# and writes version, download URL and SHA-256 of the .mcpb into server.json.
#
# Runs on macOS (lipo for the universal binary). Publishes nothing: upload the
# files to the GitHub release v<v> yourself, then run `mcp-publisher publish`.
set -eu

VERSION="${1:?usage: scripts/release.sh <version, e.g. 0.1.0>}"
REPO_URL="https://github.com/motodigitalguru-beep/ai-tresor-mcp"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="$ROOT/dist"
BUNDLE="$DIST/bundle"
LDFLAGS="-s -w -X main.version=$VERSION"

rm -rf "$DIST"
mkdir -p "$BUNDLE/server/darwin" "$BUNDLE/server/windows"
cd "$ROOT"

echo "→ go test"
go test ./...

echo "→ build"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$LDFLAGS" -o "$DIST/darwin-arm64" ./cmd/ai-tresor-mcp
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "$DIST/darwin-amd64" ./cmd/ai-tresor-mcp
lipo -create -output "$BUNDLE/server/darwin/ai-tresor-mcp" "$DIST/darwin-arm64" "$DIST/darwin-amd64"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "$BUNDLE/server/windows/ai-tresor-mcp.exe" ./cmd/ai-tresor-mcp
rm "$DIST/darwin-arm64" "$DIST/darwin-amd64"

# macOS: sign + notarize here before packing (Developer ID of the desktop app), e.g.
#   codesign --force --options runtime --timestamp --sign "Developer ID Application: …" "$BUNDLE/server/darwin/ai-tresor-mcp"
# Windows: sign ai-tresor-mcp.exe with the same certificate as the desktop app, if any.

echo "→ bundle"
sed "s/__VERSION__/$VERSION/" packaging/mcpb/manifest.json > "$BUNDLE/manifest.json"
cp assets/icon.png "$BUNDLE/icon.png"
cp LICENSE NOTICE "$BUNDLE/"
MCPB="$DIST/ai-tresor-mcp-$VERSION.mcpb"
if command -v mcpb >/dev/null 2>&1; then
  mcpb validate "$BUNDLE/manifest.json"
  mcpb pack "$BUNDLE" "$MCPB"
else
  echo "   (mcpb CLI not found: packing with zip; install with: npm install -g @anthropic-ai/mcpb)"
  (cd "$BUNDLE" && zip -qr -X "$MCPB" .)
fi

echo "→ archives"
tar -C "$BUNDLE/server/darwin" -czf "$DIST/ai-tresor-mcp_${VERSION}_darwin_universal.tar.gz" ai-tresor-mcp
(cd "$BUNDLE/server/windows" && zip -q "$DIST/ai-tresor-mcp_${VERSION}_windows_amd64.zip" ai-tresor-mcp.exe)
(cd "$DIST" && shasum -a 256 *.mcpb *.tar.gz *.zip > checksums.txt)

echo "→ server.json"
SHA="$(shasum -a 256 "$MCPB" | cut -d' ' -f1)"
python3 - "$VERSION" "$SHA" "$REPO_URL" <<'PY'
import json, sys
version, sha, repo = sys.argv[1:4]
with open("server.json") as f:
    data = json.load(f)
data["version"] = version
pkg = data["packages"][0]
pkg["version"] = version
pkg["identifier"] = f"{repo}/releases/download/v{version}/ai-tresor-mcp-{version}.mcpb"
pkg["fileSha256"] = sha
with open("server.json", "w") as f:
    json.dump(data, f, indent=2, ensure_ascii=False)
    f.write("\n")
PY

rm -rf "$BUNDLE"
echo
echo "Done. dist/:"
ls -la "$DIST"
echo
echo "server.json now points to v$VERSION (sha256 $SHA)."
