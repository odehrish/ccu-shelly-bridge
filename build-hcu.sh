#!/bin/sh
# Baut das HCU-Plugin hcu-shelly-plugin-<Version>.tar.gz (Container-Image fuer ARM64 mit Metadaten-Label)
set -e
cd "$(dirname "$0")"
VERSION=$(sed -n 's/^var version = "\(.*\)"/\1/p' bridge/hcu_main.go)
IMAGE="io/github/odehrish/shelly:$VERSION"
B=hcu/build
mkdir -p "$B"

(cd bridge && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -tags hcu -trimpath -ldflags "-s -w" -o "../$B/shelly-plugin" .)
cp hcu/Dockerfile "$B/Dockerfile"

META=$(python3 hcu/metadata.py "$VERSION")
docker build --platform linux/arm64 --provenance=false --sbom=false --label "de.eq3.hmip.plugin.metadata=$META" -t "$IMAGE" "$B"
docker save "$IMAGE" | gzip -9 > "hcu-shelly-plugin-$VERSION.tar.gz"
ls -la "hcu-shelly-plugin-$VERSION.tar.gz"
