#!/bin/sh
# Verify each archive with a disposable data directory. Do not attach the live project.
set -eu
cd "$(dirname "$0")/../.."
[ "$#" -gt 0 ] || set -- amd64 arm64
tag=local/xgm-panel:1.0.0
cleanup() {
 if [ -n "${id:-}" ]; then docker rm -f "$id" >/dev/null; fi
}
trap cleanup EXIT
for arch do
 docker load -i "release/xgm-panel-$arch.tar.gz"
 test "$(docker image inspect "$tag" --format '{{.Architecture}}')" = "$arch"
 docker run --rm --platform "linux/$arch" --network none --entrypoint /xray "$tag" version
 id=$(docker run --platform "linux/$arch" --detach --read-only --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /data:rw,noexec,nosuid,size=8m -p 127.0.0.1::8787 "$tag")
 host=$(docker port "$id" 8787/tcp)
 url="http://$host"
 attempts=0
 until curl --max-time 2 -fs --noproxy '*' "$url/" | grep -q '/app.js'; do
  attempts=$((attempts+1))
  if [ "$attempts" -ge 15 ]; then docker logs "$id"; exit 1; fi
  sleep 1
 done
 curl -fsS --noproxy '*' -H 'X-XGM: 1' -H 'Content-Type: application/json' -d '{"Action":"auth"}' "$url/api" | grep -q '"First":true'
 echo "PASS $arch panel startup"
 cleanup
 id=
done
