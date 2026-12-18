#!/bin/sh
# mkapp.sh – sestaví macOS aplikaci Inotia3.app s přibaleným APK hry (Contents/Resources).
#
#	./mkapp.sh [cesta/k/inotia3.apk] [výstupní složka]
#
# Bez APK vezme první *.apk ze složky src/. Výstup: build/Inotia3.app (universal arm64 + amd64).
set -eu
cd "$(dirname "$0")"

apk=${1:-}
if [ -z "$apk" ]; then
	apk=$(ls src/*.apk 2>/dev/null | head -n 1 || true)
fi
[ -n "$apk" ] && [ -f "$apk" ] || { echo "zadej cestu k APK hry: ./mkapp.sh hra.apk" >&2; exit 1; }
out=${2:-build}
app="$out/Inotia3.app"
rev=$(sed -n 's/^const PortRevision = \([0-9]*\).*/\1/p' app/app.go)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "překlad (arm64, amd64)…"
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$tmp/inotia3_arm64" ./cmd/inotia3
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$tmp/inotia3_amd64" ./cmd/inotia3

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/Inotia3" "$tmp/inotia3_arm64" "$tmp/inotia3_amd64"

echo "ikona…"
go run ./cmd/mkicon -icns "$app/Contents/Resources/Inotia3.icns" -syso "$tmp" "$apk" >/dev/null

cp "$apk" "$app/Contents/Resources/inotia3.apk"

cat >"$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Inotia 3</string>
	<key>CFBundleDisplayName</key><string>Inotia 3: Children of Carnia</string>
	<key>CFBundleIdentifier</key><string>inotia3.port</string>
	<key>CFBundleExecutable</key><string>Inotia3</string>
	<key>CFBundleIconFile</key><string>Inotia3</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>1.4.5.$rev</string>
	<key>CFBundleVersion</key><string>$rev</string>
	<key>LSMinimumSystemVersion</key><string>11.0</string>
	<key>LSApplicationCategoryType</key><string>public.app-category.role-playing-games</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>NSSupportsAutomaticGraphicsSwitching</key><true/>
</dict>
</plist>
EOF

# podpis ad hoc (bez něj macOS na Apple Silicon balíček se změněným obsahem nespustí)
xattr -cr "$app" # iCloud a cp přidávají atributy, s nimiž codesign odmítne podepsat
codesign --force --deep --sign - "$app"

echo "hotovo: $app"
