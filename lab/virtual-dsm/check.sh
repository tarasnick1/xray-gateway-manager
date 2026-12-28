#!/bin/sh
# Run on the Docker host. A successful check never starts DSM.
set -eu
cd "$(dirname "$0")"
docker compose -f compose.yaml config --quiet
docker info --format 'Docker {{.ServerVersion}} · {{.OperatingSystem}} · {{.Architecture}}'
if [ "$(uname -s)" != Linux ]; then
 echo "Virtual DSM requires a compatible Synology host with KVM. Docker Desktop for macOS is unsupported." >&2
 exit 2
fi
for dev in /dev/kvm /dev/net/tun; do
 if ! test -c "$dev"; then echo "Missing device $dev" >&2; exit 2; fi
done
available=$(df -Pk . | awk 'END{print $4}')
if [ "$available" -lt 16777216 ]; then echo 'At least 16 GiB free space required.' >&2; exit 2; fi
echo "Device and disk checks passed. Confirm DSM license, free RAM and loopback ports before starting."
