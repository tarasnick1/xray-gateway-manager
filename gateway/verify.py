"""Check the actual docker save layers, CPU, entrypoint and credentials boundary."""
import gzip
import hashlib
import io
import json
import sys
import tarfile
from pathlib import Path


def require(ok, message):
    if not ok:
        raise ValueError(message)


archive = Path(sys.argv[1])
arch = sys.argv[2]
required = {"usr/bin/xray", "usr/bin/hev-socks5-tunnel", "entrypoint.sh",
            "etc/hev.yml", "etc/ssl/certs/ca-certificates.crt"}
with tarfile.open(archive) as tar:
    def read(path):
        return tar.extractfile(path).read()

    manifest, = json.loads(read("manifest.json"))
    conf = json.loads(read(manifest["Config"]))
    require(conf["os"] == "linux" and conf["architecture"] == "arm", "wrong OS/CPU")
    require(conf.get("variant") == arch[3:], "wrong ARM variant")
    require(conf["config"]["Entrypoint"] == ["/entrypoint.sh"], "wrong entrypoint")
    diffs = conf["rootfs"]["diff_ids"]
    require(len(manifest["Layers"]) == len(diffs), "missing layer")
    for path, diff in zip(manifest["Layers"], diffs):
        data = read(path)
        if data[:2] == b"\x1f\x8b":
            data = gzip.decompress(data)
        require("sha256:" + hashlib.sha256(data).hexdigest() == diff, "corrupt layer")
        with tarfile.open(fileobj=io.BytesIO(data)) as layer:
            for f in layer:
                name = f.name.removeprefix("./")
                require(not name.endswith(("config.json", "proxies.json", "state.json", "admin-password.txt")), name)
                if name == "usr/bin/xray":
                    require(("GOARM=" + arch[-1]).encode() in layer.extractfile(f).read(), "wrong GOARM")
                required.discard(name)
require(not required, "missing files: " + str(required))
print("PASS", arch, archive.name, len(diffs), "layers")
