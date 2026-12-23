#!/bin/sh
# usage: scripts/macos-app.sh OUTDIR  (builds DemiGlass.app zips for arm64 and amd64)
set -e
out=$(realpath "${1:?usage: macos-app.sh OUTDIR}")
for arch in arm64 amd64; do
	tmp=$(mktemp -d)
	app=$tmp/DemiGlass.app
	mkdir -p "$app/Contents/MacOS"
	CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -o "$app/Contents/MacOS/demiglass" ./examples/gallery
	cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>DemiGlass Gallery</string>
<key>CFBundleIdentifier</key><string>org.example.demiglass.gallery</string>
<key>CFBundleExecutable</key><string>demiglass</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
<key>NSHighResolutionCapable</key><true/>
<key>LSMinimumSystemVersion</key><string>11.0</string>
</dict></plist>
PLIST
	chmod +x "$app/Contents/MacOS/demiglass"
	(cd "$tmp" && zip -qry "$out/DemiGlass-macos-$arch.zip" DemiGlass.app)
	rm -rf "$tmp"
done
