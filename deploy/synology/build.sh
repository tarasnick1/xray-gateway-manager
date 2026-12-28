#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
[ "$#" -gt 0 ] || set -- amd64 arm64
mkdir -p release
./build.sh "$@"
for arch do
 case "$arch" in
  amd64|arm64) platform=linux/$arch ;;
  armv7|armv5) platform=linux/arm/${arch#arm} ;;
  *) echo "unsupported platform: $arch" >&2;exit 2 ;;
 esac
 tag=local/xgm-panel:1.0.0
 docker buildx build --platform "$platform" --load --provenance=false --sbom=false -t "$tag" .
 docker save -o "dist/panel-$arch.tar" "$tag"
 gzip -c "dist/panel-$arch.tar" > "release/xgm-panel-$arch.tar.gz"
done
cp deploy/synology/compose.yaml release/synology-compose.yaml
