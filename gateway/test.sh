#!/bin/sh
# Isolated Linux guest. No real proxy credentials, upstream network or host TUN.
set -eu
cd "$(dirname "$0")/.."
[ "$#" -gt 0 ] || set -- armv5 armv7
if [ -z "${XGM_VM_IMAGE:-}" ]; then
 XGM_VM_IMAGE=local/xgm-test-vm:1
 docker build -t "$XGM_VM_IMAGE" gateway/tests
fi
tmp=$(mktemp -d "$PWD/dist/vm.XXXXXX")
cleanup() {
 if [ -n "${container:-}" ]; then docker rm "$container" >/dev/null; fi
 rm -f "$tmp/rootfs.tar" "$tmp/vm-init" "$tmp/vm-run.sh"
 rmdir "$tmp"
}
trap cleanup EXIT
cp gateway/tests/vm-* "$tmp/"
for arch do
 case "$arch" in
 armv5) cpu=cortex-a15,vfp=off,neon=off ;;
 armv7) cpu=cortex-a15 ;;
 *) exit 2 ;;
 esac
 python3 gateway/verify.py "release/xray-$arch.tar" "$arch"
 docker load -i "release/xray-$arch.tar"
 tag="local/xgm-gateway:26.12.22-$arch"
 platform="linux/arm/${arch#arm}"
 container=$(docker create --platform "$platform" "$tag")
 docker export "$container" > "$tmp/rootfs.tar"
 docker rm "$container" >/dev/null
 container=
 log="dist/$arch-vm.log"
 docker run --rm --network none -e ARM_CPU="$cpu" -v "$tmp:/src:ro" "$XGM_VM_IMAGE" sh /src/vm-run.sh >"$log" 2>&1 || { tail -40 "$log";exit 1; }
 for mark in GATEWAY_READY ARP_PING_OK ARM_GATEWAY_TEST_OK ARM_UDP_TEST_OK VM_SHUTDOWN_OK;do
  grep "$mark" "$log" || { tail -40 "$log";exit 1; }
 done
done
