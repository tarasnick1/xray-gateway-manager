#!/bin/sh
set -eu
fail() { echo "ERROR: $*" >&2; exit 1; }
cfg=/etc/xray/config.json
[ -s "$cfg" ] || fail "mount $cfg read-only"
# This gateway uses a single SOCKS inbound. Keep the original file intact and
# pass credentials via a pipe, including when the mount is readable only by root.
config() {
  sed -E 's/("listen"[[:space:]]*:[[:space:]]*)"0\.0\.0\.0"/\1"127.0.0.1"/g' "$cfg"
}
if [ "${1:-}" = check ]; then
  config | setuidgid nobody /usr/bin/xray run -test -format json -c stdin:
  exit $?
fi
stop() {
  trap - EXIT TERM INT
  for pid in ${hev_pid:-} ${xray_pid:-}; do kill "$pid" 2>/dev/null || :; done
  wait || :
}
trap stop EXIT
trap 'exit 0' TERM INT
config | setuidgid nobody /usr/bin/xray run -format json -c stdin: &
xray_pid=$!
i=0
# Some container environments restrict /proc/net/tcp. Check the socket directly.
until nc -z -w 1 127.0.0.1 1080 >/dev/null 2>&1; do
  kill -0 "$xray_pid" 2>/dev/null || fail 'Xray startup failed'
  i=$((i+1)); [ "$i" -lt 150 ] || fail 'expected SOCKS on 127.0.0.1:1080'
  sleep 0.1
done
echo 'SOCKS ready on 127.0.0.1:1080'
if [ "${1:-}" = socks ]; then wait "$xray_pid"; exit $?; fi
iface=$(ip route show | awk '/^default / {for(i=1;i<NF;i++) if($i=="dev"){print $(i+1);exit}}')
[ -n "$iface" ] || fail 'no IPv4 default route on veth'
[ -c /dev/net/tun ] || fail '/dev/net/tun unavailable'
if [ "$(cat /proc/sys/net/ipv4/ip_forward)" != 1 ]; then
  echo 1 > /proc/sys/net/ipv4/ip_forward || fail 'IPv4 forwarding disabled'
fi
/usr/bin/hev-socks5-tunnel /etc/hev.yml &
hev_pid=$!
i=0
until ip -4 addr show dev tun0 2>/dev/null | grep -q 'inet 198.18.0.1/'; do
  kill -0 "$hev_pid" 2>/dev/null || fail 'HEV startup failed'
  i=$((i+1)); [ "$i" -lt 100 ] || fail 'tun0 unavailable'
  sleep 0.1
done
# RouterOS 7.25.3 puts local at 200. Leave ARP and local delivery ahead
# of the ingress rule, but route forwarded packets before main. Xray's local
# connections, DNS and return packets from tun0 use the original main table.
ip route replace default dev tun0 table 110
ip rule add iif "$iface" lookup 110 pref 1000 || fail 'cannot set ingress rule for table 110'
echo "GATEWAY_READY $iface -> tun0 -> Xray (IPv4)"
while kill -0 "$xray_pid" 2>/dev/null && kill -0 "$hev_pid" 2>/dev/null; do sleep 2; done
fail 'Xray or HEV terminated'
