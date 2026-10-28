#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
build_dir=$(mktemp -d /tmp/ksana-build.XXXXXX)
trap 'rm -rf "$build_dir"' EXIT
app="$build_dir/kSana.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=14.0 go build -trimpath -ldflags="-s -w" -o "$app/Contents/MacOS/kSana" ./cmd/kSana
cp internal/app/assets/lucide/LICENSE "$app/Contents/Resources/Lucide-LICENSE"
cp internal/app/assets/lucide/README.md "$app/Contents/Resources/Lucide-NOTICE.md"
cp packaging/Info.plist "$app/Contents/Info.plist"
cp packaging/brand/kSana.icns "$app/Contents/Resources/kSana.icns"
codesign --force --sign - --identifier dev.ksana.app --timestamp=none "$app"
codesign --verify --deep --strict "$app"
mkdir -p dist
if [ -d dist/kSana.app ]; then
    mv dist/kSana.app "$build_dir/previous.app"
fi
mv "$app" dist/kSana.app
echo "Built dist/kSana.app"
