#!/usr/bin/env python3
"""The files a GitHub release needs for the updates (SPEC.md 1.2 and 7,
Updates; ROADMAP 5g), from a release's netplay-kit.zip and server builds:

  tools/make_update_assets.py --kit releases/v0.9/netplay-kit.zip \
      --server releases/v0.9/server --version v0.9 --repo owner/name \
      --timestamp 1764000000 --key <ed25519 private key, PEM> --out releases/v0.9/github

Into --out, every file to attach to the release, flat (GitHub keeps no
folders):
  - each SD card file of the kit under a name GitHub keeps as it is
    (Bubble Bobble (netplay).mra -> Bubble.Bobble.netplay.mra);
  - netplay_db.json.zip: downloader's database (db_id misternetplay; its
    docs/custom-databases.md): every one of those files with its path on the
    SD card, MD5, size and its URL in this release (releases/download/<ver>/),
    which never changes; downloader_misternetplay.ini in the kit points at
    releases/latest/download/netplay_db.json.zip;
  - the server builds, server-manifest.json (version, size and SHA-256 per
    platform) and server-manifest.json.sig, its ed25519 signature
    (openssl pkeyutl), which the servers check with the public key built in.

--base-url replaces https://github.com/<repo>/releases/ (the tests' fake
release); --no-server leaves the server's files out.
"""
import argparse
import hashlib
import io
import json
import os
import re
import shutil
import subprocess
import sys
import zipfile

DB_ID = "misternetplay"
SKIP = {"md5sums.txt", "downloader_misternetplay.ini"}
SERVERS = {"windows-amd64": "netplay-server.exe", "linux-amd64": "netplay-server-linux-amd64",
           "linux-arm64": "netplay-server-linux-arm64", "linux-armv7": "netplay-server-linux-armv7"}
VERSION_RE = re.compile(r"^v[0-9]{1,4}(\.[0-9]{1,4}){1,3}$")


def asset_name(path):
    """A file's name as GitHub keeps it: letters, digits, '.', '-', '_'."""
    n = re.sub(r"[^A-Za-z0-9._-]+", ".", os.path.basename(path)).strip(".")
    return re.sub(r"\.{2,}", ".", n)


def tangle(path):
    """Dated cores of one kind are one thing across releases (NES_netplay_*)."""
    m = re.match(r"^(.*)_[0-9]{8}\.rbf$", os.path.basename(path))
    return DB_ID + "_" + m.group(1) if m else None


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--kit", required=True)
    ap.add_argument("--server")
    ap.add_argument("--version", required=True)
    ap.add_argument("--repo", required=True)
    ap.add_argument("--timestamp", type=int, required=True)
    ap.add_argument("--key")
    ap.add_argument("--out", required=True)
    ap.add_argument("--base-url")
    ap.add_argument("--no-server", action="store_true")
    a = ap.parse_args()
    if not VERSION_RE.match(a.version):
        sys.exit("make_update_assets: the version must be vX.Y (a release)")
    if not re.match(r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$", a.repo):
        sys.exit("make_update_assets: --repo owner/name")
    base = a.base_url or "https://github.com/%s/releases/" % a.repo
    url = base + "download/" + a.version + "/"
    if os.path.exists(a.out):
        sys.exit("make_update_assets: %s exists already" % a.out)
    os.makedirs(a.out)
    names = {}

    def put(name, data, what):
        if name in names:
            sys.exit("make_update_assets: %s and %s are both %s on the release" % (names[name], what, name))
        names[name] = what
        with open(os.path.join(a.out, name), "wb") as f:
            f.write(data)

    files, folders = {}, {}
    with zipfile.ZipFile(a.kit) as z:
        for info in sorted(z.infolist(), key=lambda i: i.filename):
            path = info.filename
            if info.is_dir() or path in SKIP:
                continue
            if path.startswith("/") or ".." in path.split("/") or "\\" in path:
                sys.exit("make_update_assets: a strange path in the kit: %r" % path)
            data = z.read(info)
            name = asset_name(path)
            put(name, data, path)
            e = {"hash": hashlib.md5(data).hexdigest(), "size": len(data), "url": url + name}
            t = tangle(path)
            if t:
                e["tangle"] = [t]
            files[path] = e
            parts = path.split("/")[:-1]
            for i in range(1, len(parts) + 1):
                folders["/".join(parts[:i])] = {}
    if "MiSTer_online" not in files:
        sys.exit("make_update_assets: no MiSTer_online in the kit")
    db = {"v": 1, "db_id": DB_ID, "timestamp": a.timestamp, "files": files, "folders": folders}
    raw = json.dumps(db, indent=1, sort_keys=True).encode()
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        zi = zipfile.ZipInfo("netplay_db.json", date_time=(1980, 1, 1, 0, 0, 0))
        zi.compress_type = zipfile.ZIP_DEFLATED
        z.writestr(zi, raw)
    put("netplay_db.json.zip", buf.getvalue(), "the database")

    if not a.no_server:
        if not a.server or not a.key:
            sys.exit("make_update_assets: --server and --key (or --no-server)")
        man = {"format": 1, "version": a.version, "files": {}}
        for plat, name in sorted(SERVERS.items()):
            with open(os.path.join(a.server, name), "rb") as f:
                data = f.read()
            put(name, data, "the server for " + plat)
            man["files"][plat] = {"name": name, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}
        mraw = json.dumps(man, indent=1, sort_keys=True).encode() + b"\n"
        put("server-manifest.json", mraw, "the server's manifest")
        mpath = os.path.join(a.out, "server-manifest.json")
        spath = mpath + ".sig"
        r = subprocess.run(["openssl", "pkeyutl", "-sign", "-inkey", a.key, "-rawin", "-in", mpath, "-out", spath],
                           capture_output=True, text=True)
        if r.returncode != 0 or os.path.getsize(spath) != 64:
            sys.exit("make_update_assets: signing the manifest: " + r.stderr.strip())
        names["server-manifest.json.sig"] = "its signature"
        # the signature checks with the public half (as the servers check it)
        pub = os.path.join(a.out, ".pub.pem")
        subprocess.run(["openssl", "pkey", "-in", a.key, "-pubout", "-out", pub], check=True, capture_output=True)
        v = subprocess.run(["openssl", "pkeyutl", "-verify", "-pubin", "-inkey", pub, "-rawin", "-in", mpath, "-sigfile", spath],
                           capture_output=True, text=True)
        os.remove(pub)
        if v.returncode != 0:
            sys.exit("make_update_assets: the signature does not verify: " + v.stdout + v.stderr)
    print("%d files for the release in %s (%d in the database)" % (len(names), a.out, len(files)))


if __name__ == "__main__":
    main()
