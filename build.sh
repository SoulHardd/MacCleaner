#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
app=build/MacCleaner.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp packaging/Info.plist "$app/Contents/"
swift packaging/icon.swift build/MacCleaner.iconset "$app/Contents/Resources/MacCleaner.icns"
cp build/MacCleaner.iconset/icon_128x128.png ui/logo.png
go build -tags desktop,production -trimpath -o "$app/Contents/MacOS/MacCleaner" .
codesign --force --sign - "$app"
codesign --verify --strict "$app"
