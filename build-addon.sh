#!/bin/sh
# Baut das Add-on-Paket ccu-shelly-bridge-<Version>.tar.gz
set -e
cd "$(dirname "$0")"
VERSION=$(sed -n 's/^var version = "\(.*\)"/\1/p' bridge/main.go)
OUT=build/pkg
rm -rf build
mkdir -p "$OUT/addon/www" "$OUT/addon/rc.d" "$OUT/addon/bin"

(cd ui && npm run build)
cp -R ui/dist/. "$OUT/addon/www/"
cp addon/www/api.cgi "$OUT/addon/www/api.cgi"

cd bridge
for t in arm:arm:6 arm64:arm64: amd64:amd64:; do
  name=${t%%:*}; rest=${t#*:}; goarch=${rest%%:*}; goarm=${rest#*:}
  CGO_ENABLED=0 GOOS=linux GOARCH=$goarch GOARM=$goarm go build -trimpath -ldflags "-s -w" -o "../$OUT/addon/bin/shellybridge-$name" .
done
cd ..

cp addon/update_script "$OUT/update_script"
cp addon/rc.d/shellybridge "$OUT/addon/rc.d/shellybridge"
echo "$VERSION" > "$OUT/addon/VERSION"
chmod 755 "$OUT/update_script" "$OUT/addon/rc.d/shellybridge" "$OUT/addon/www/api.cgi" "$OUT"/addon/bin/*
tar -C "$OUT" --owner=0 --group=0 -czf "ccu-shelly-bridge-$VERSION.tar.gz" update_script addon
ls -la "ccu-shelly-bridge-$VERSION.tar.gz"
