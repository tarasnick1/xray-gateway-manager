#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
[ "$#" -gt 0 ] || set -- armv5 armv7
for arch do
 case "$arch" in armv5|armv7) ;; *) echo "expected armv5 or armv7" >&2; exit 2;; esac
done
python3 fetch-xray.py --gateway "$@"
mkdir -p release
for arch do
 ctx="dist/context-$arch"
 mkdir -p "$ctx"
 cp gateway/Dockerfile gateway/.dockerignore gateway/entrypoint.sh gateway/hev.yml "$ctx/"
 cp dist/hev dist/LICENSE.hev dist/ca-certificates.crt "$ctx/"
 cp dist/LICENSE.Xray "$ctx/LICENSE"
 cp "dist/xray-$arch" "$ctx/xray"
 platform="linux/arm/${arch#arm}"
 tag="local/xgm-gateway:26.12.22-$arch"
 docker buildx build --platform "$platform" --provenance=false --sbom=false --load -t "$tag" "$ctx"
 docker save -o "release/xray-$arch.tar" "$tag"
 python3 gateway/verify.py "release/xray-$arch.tar" "$arch"
done
