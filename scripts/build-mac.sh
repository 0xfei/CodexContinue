#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
case "$#:${1:-}" in
  0:) ;;
  1:--app)
    if [[ -e dist/CodeTinue.app || -L dist/CodeTinue.app ]]; then
      echo "dist/CodeTinue.app already exists. Move it aside before rebuilding." >&2
      exit 1
    fi ;;
  *) echo "Usage: bash scripts/build-mac.sh [--app]" >&2; exit 2 ;;
esac
export GOENV=off GOTOOLCHAIN=local GOWORK=off GOFLAGS='' GOOS=darwin GOARCH=arm64
export MACOSX_DEPLOYMENT_TARGET=26.0
unset CC_PUBLIC_SMOKE CC_LOCAL_REGION CODETINUE_FIXTURE
[[ $(uname -m) == arm64 && $(uname -s) == Darwin ]]
template=marketplace/plugins/codetinue
manifest=.codex-plugin/plugin.json
version=$(plutil -extract version raw "$template/$manifest")
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+-alpha\.[0-9]+$ ]]
mkdir -p build dist
tmp=$(mktemp -d "$PWD/build/package.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
app="$tmp/CodeTinue.app"
contents="$app/Contents"
res="$contents/Resources"
plugin="$res/$template"
bin="$contents/Helpers"
icons="$tmp/CodeTinue.iconset"
mkdir -p "$contents/MacOS" "$res/marketplace/.agents/plugins" "$bin" "$icons" "$plugin/.codex-plugin" "$plugin/assets" build/SwiftModules
go mod verify
GOFLAGS=$(python3 scripts/tags.py)
go test -mod=readonly -count=1 ./...
go vet -mod=readonly ./...
go build -mod=readonly -buildvcs=false -trimpath -ldflags="-s -w -X main.version=$version" -o "$bin/continue" ./host
swift=(xcrun swiftc -Osize -target arm64-apple-macosx26.0 -module-cache-path "$PWD/build/SwiftModules")
"${swift[@]}" -parse-as-library mac/Pair.swift -o "$bin/Pair"
"${swift[@]}" mac/Manager.swift -o "$contents/MacOS/CodeTinue"
"${swift[@]}" scripts/Icon.swift -o "$tmp/draw"
"$tmp/draw" "$icons" "$res/CodeTinue.icns"
cp "$icons/icon_256x256.png" "$plugin/assets/icon.png"
cp marketplace/.agents/plugins/marketplace.json "$res/marketplace/.agents/plugins/"
cp "$template/$manifest" "$plugin/$manifest"
cp "$template/.mcp.json" "$plugin/"
python3 scripts/notices.py "$bin/continue" --inventory "$tmp/inventory.json" > "$plugin/THIRD-PARTY-NOTICES.txt"
cp README.md "$res/README.txt"
cat > "$contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>CodeTinue</string>
<key>CFBundleName</key><string>CodeTinue</string>
<key>CFBundleIconFile</key><string>CodeTinue.icns</string>
<key>CFBundleIdentifier</key><string>local.codetinue.manager</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>${version##*.}</string>
<key>CFBundleShortVersionString</key><string>${version%%-*}</string>
<key>CodeTinueVersion</key><string>$version</string>
<key>LSMinimumSystemVersion</key><string>26.0</string>
</dict></plist>
PLIST
for component in "$bin/continue" "$bin/Pair"; do
  codesign --force --sign - --options runtime --identifier "local.codetinue.$(basename "$component")" "$component"
  codesign --verify --strict "$component"
done
codesign --force --sign - --options runtime "$app"
codesign --verify --deep --strict "$app"
[[ $("$bin/continue" version) == "$version" ]]
archive="CodeTinue-$version-macos-arm64-local.zip"
python3 scripts/archive.py "$tmp" "$archive"
python3 scripts/verify.py "$tmp/$archive" "$version"
mv "$tmp/$archive" "dist/$archive"
mv "$tmp/inventory.json" "dist/CodeTinue-$version-host-inventory.json"
(cd dist && shasum -a 256 "$archive" > "$archive.sha256" && shasum -a 256 -c "$archive.sha256")
if [[ ${1:-} == --app ]]; then
  # Move the same bundle that passed archive verification. Never install it here.
  /bin/mv -n "$app" dist/
  [[ ! -e "$app" ]]
  codesign --verify --deep --strict dist/CodeTinue.app
  echo "Ready: dist/CodeTinue.app"
fi
