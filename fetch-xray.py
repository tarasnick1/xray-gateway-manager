"""Download pinned artifacts. Only files verified against the pins enter dist/."""
import argparse
from hashlib import sha256
from pathlib import Path
from subprocess import run
from tempfile import TemporaryDirectory
from zipfile import ZipFile

DIST = Path(__file__).resolve().parent / "dist"
XRAY = "https://github.com/XTLS/Xray-core/releases/download/v26.12.22/Xray-linux-{}.zip"
ASSETS = {
    "arm64": ("arm64-v8a", "8285bb6947cd549abdee391ec022860bdf1230a410b4fc57bd2ecbedbe9c4bd6"),
    "amd64": ("64", "70d9c5eaee8950b117c1a00ee118ae1e65d3bfd4217c7447a4b37b0cb9d7d34e"),
    "armv5": ("arm32-v5", "eaf3c03d664476b072e902e36c351dab5ffeb59a93fe480fceb852c92704c6db"),
    "armv7": ("arm32-v7a", "e3cc6a228c80c19083cb5a4499d84c060bfa27f8273af22ef88a74ca0aa3cfe6"),
}
HEV = {
    "hev": ("https://github.com/heiher/hev-socks5-tunnel/releases/download/2.21.0/hev-socks5-tunnel-linux-arm32",
            "0eef9931bc319dc91e68ce31e30f3be465805a40f1b324ac1deabc22e021f618"),
    "LICENSE.hev": ("https://raw.githubusercontent.com/heiher/hev-socks5-tunnel/2.21.0/LICENSE",
                    "3cca1a91ca82e9b9c41852945ef15858f932828ceeb765b86bc1fe3f39127514"),
}
CA = ("https://curl.se/ca/cacert-2026-12-03.pem",
      "e356a5219f234da64b8589947e3a6f1ed9fc0906358c8d354d804bf3c0ff2f12")


def verified(url, digest):
    cache = DIST / "cache" / digest
    if not cache.exists():
        with TemporaryDirectory(dir=cache.parent) as tmp:
            temp = Path(tmp) / "asset"
            run(["curl", "--proto", "=https", "--retry", "3", "--max-time", "180",
                 "-fsSL", url, "-o", str(temp)], check=True)
            if sha256(temp.read_bytes()).hexdigest() != digest:
                raise ValueError("Unexpected digest for " + url)
            temp.replace(cache)
    if sha256(cache.read_bytes()).hexdigest() != digest:
        raise ValueError("Corrupt cached asset " + str(cache))
    return cache


if __name__ == "__main__":
    cli = argparse.ArgumentParser()
    cli.add_argument("--gateway", action="store_true", help="also fetch HEV for RouterOS")
    cli.add_argument("architectures", nargs="*")
    args = cli.parse_args()
    (DIST / "cache").mkdir(parents=True, exist_ok=True)
    for arch in args.architectures or ASSETS:
        if arch not in ASSETS:
            cli.error("unknown architecture")
        platform, checksum = ASSETS[arch]
        with ZipFile(verified(XRAY.format(platform), checksum)) as archive:
            binary = DIST / ("xray-" + arch)
            binary.write_bytes(archive.read("xray"))
            binary.chmod(0o755)
            (DIST / "LICENSE.Xray").write_bytes(archive.read("LICENSE"))
    (DIST / "ca-certificates.crt").write_bytes(verified(*CA).read_bytes())
    if args.gateway:
        for name, asset in HEV.items():
            (DIST / name).write_bytes(verified(*asset).read_bytes())
