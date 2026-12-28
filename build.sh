#!/bin/sh
set -eu
cd "$(dirname "$0")"
[ "$#" -gt 0 ] || set -- amd64 arm64 armv5 armv7
python3 fetch-xray.py "$@"
export CGO_ENABLED=0 GOOS=linux
for target do
 case "$target" in
   armv5|armv7) export GOARCH=arm GOARM="${target#armv}" ;;
   amd64|arm64) export GOARCH="$target"; unset GOARM ;;
   *) exit 2 ;;
 esac
 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "dist/xgm-linux-$target" .
done
