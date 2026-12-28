#!/bin/sh
# Run *inside* the guest via SSH. Pass a directory containing the release files.
set -eu
release=$(cd "${1:-.}" && pwd)
case "$(docker info --format '{{.Architecture}}')" in
 x86_64|amd64) arch=amd64 ;;
 aarch64|arm64) arch=arm64 ;;
 *) echo "No matching release for this architecture" >&2; exit 2 ;;
esac
image="xgm-panel-$arch.tar.gz"
verify() {
 cd "$release"
 for f in "$image" synology-compose.yaml; do
  hash=$(awk -v f="$f" '$2==f {print $1}' SHA256SUMS)
  test -n "$hash" && test "$hash" = "$(sha256sum "$f" | awk '{print $1}')" || exit 1
 done
}
(verify)
if docker compose version >/dev/null 2>&1; then
 compose() { docker compose -p "$project" -f "$testdir/compose.yaml" "$@"; }
else
 command -v docker-compose >/dev/null
 compose() { docker-compose -p "$project" -f "$testdir/compose.yaml" "$@"; }
fi
project=xgmcheck$$
testdir=$(mktemp -d "$release/.xgm-check.XXXXXX")
chmod 700 "$testdir"
mkdir -m 700 "$testdir/data"
sed -e 's/127.0.0.1:8787:8787/127.0.0.1:28787:8787/' -e 's/127.0.0.1:10881:1080/127.0.0.1:20881:1080/' "$release/synology-compose.yaml" >"$testdir/compose.yaml"
compose config >/dev/null
# Loading the release may otherwise replace the tag used by a running installation.
tag=local/xgm-panel:1.0.0
if docker image inspect "$tag" >/dev/null 2>&1; then
 echo 'Release tag exists. Reusing it only if the image ID matches the archive.'
 archive_id=$(gzip -dc "$release/$image" | tar -xOf - manifest.json | sed -n 's|.*"Config"[ ]*:[ ]*"blobs/sha256/\([a-f0-9]*\)".*|\1|p')
 installed=$(docker image inspect "$tag" --format '{{.Id}}')
 if [ "sha256:$archive_id" != "$installed" ]; then
  # Containerd reports the OCI manifest digest rather than the config ID.
  gzip -dc "$release/$image" | tar -xOf - index.json | grep -Fq "\"digest\":\"$installed\"" || {
   echo 'A different image owns the release tag. Use a clean test environment.' >&2
   exit 1
  }
 fi
else
 docker load -i "$release/$image"
fi
test "$(docker image inspect "$tag" --format '{{.Architecture}}')" = "$arch"
trap 'compose down; echo "Test directory: $testdir"' EXIT
ready() {
 n=0
 until curl -fs --noproxy '*' --max-time 3 -H 'X-XGM: 1' -H 'Content-Type: application/json' -d '{"Action":"auth"}' http://127.0.0.1:28787/api | grep -q '"First":true'; do
  n=$((n+1))
  if [ "$n" -ge 25 ]; then compose logs --tail 20 panel;exit 1;fi
  sleep 1
 done
 curl -fsS --noproxy '*' --max-time 5 http://127.0.0.1:28787/ | grep -q '/app.js'
}
compose up -d
ready
compose exec -T panel /xray version
test -s "$testdir/data/admin-password.txt"
before=$(ls -i "$testdir/data/admin-password.txt" | awk '{print $1}')
compose up -d --force-recreate
ready
test "$before" = "$(ls -i "$testdir/data/admin-password.txt" | awk '{print $1}')"
echo "PASS $arch · API, HTML, Xray and recreation with mounted data"
