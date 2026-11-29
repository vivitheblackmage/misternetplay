#!/usr/bin/env python3
"""T3u (SPEC.md 1.2, Updates): a release's update database run by MiSTer
Downloader itself (MiSTer-devel/Downloader_MiSTer, as update_all runs it) on
a fake SD card, the files coming from a fake GitHub release through a local
proxy.

  python3 -I tools/test_update_db.py releases/v0.9/netplay-kit.zip v0.9

1. The kit's downloader_misternetplay.ini (when it has one) is the drop-in
   downloader reads: section misternetplay, db_url the repository's
   releases/latest/download/netplay_db.json.zip.
2. A card with the official MiSTer, MiSTer.ini, a netplay.ini of its own and
   only the drop-in: downloader installs every kit file (MD5 as in the kit),
   and MiSTer, MiSTer.ini and netplay.ini are as they were.
3. A next release (a new MiSTer_online, a NES core of a later date): the new
   ones come, the older NES core goes, the rest stays, still nothing of the
   player's touched.
4. The drop-in removed: downloader leaves the files alone.

Downloader's source: $NP_DOWNLOADER, else ~/.cache/netplay/Downloader_MiSTer
(cloned at the commit below the first time). Its URLs must not be localhost
or a private address, so the fake release is http://netplay-update.test/,
reached through HTTP_PROXY.
"""
import hashlib
import http.server
import io
import json
import os
import shutil
import subprocess
import sys
import tempfile
import threading
import urllib.parse
import zipfile

DOWNLOADER_GIT = "https://github.com/MiSTer-devel/Downloader_MiSTer.git"
DOWNLOADER_COMMIT = "5d07713"
HOST = "netplay-update.test"
REPO = "owner/misternetplay"
here = os.path.dirname(os.path.abspath(__file__))
fails = 0


def check(ok, what):
    global fails
    print(("PASS " if ok else "FAIL ") + what)
    if not ok:
        fails += 1


def downloader_src():
    d = os.environ.get("NP_DOWNLOADER") or os.path.expanduser("~/.cache/netplay/Downloader_MiSTer")
    if not os.path.isdir(os.path.join(d, "src", "downloader")):
        subprocess.run(["git", "clone", "-q", DOWNLOADER_GIT, d], check=True)
        subprocess.run(["git", "-C", d, "checkout", "-q", DOWNLOADER_COMMIT], check=True)
    return d


def md5(path):
    with open(path, "rb") as f:
        return hashlib.md5(f.read()).hexdigest()


def kit_files(kit):
    with zipfile.ZipFile(kit) as z:
        return {i.filename: hashlib.md5(z.read(i)).hexdigest() for i in z.infolist()
                if not i.is_dir() and i.filename not in ("md5sums.txt", "downloader_misternetplay.ini")}


def assets(kit, ver, out, ts):
    r = subprocess.run([sys.executable, "-I", os.path.join(here, "make_update_assets.py"), "--kit", kit, "--version", ver,
                        "--repo", REPO, "--timestamp", str(ts), "--out", out, "--no-server",
                        "--base-url", "http://%s/%s/releases/" % (HOST, REPO)], capture_output=True, text=True)
    if r.returncode != 0:
        sys.exit("make_update_assets: " + r.stdout + r.stderr)


def next_kit(kit, out):
    """The next release: MiSTer_online changed, the NES core of a later date."""
    with zipfile.ZipFile(kit) as z, zipfile.ZipFile(out, "w") as o:
        for i in z.infolist():
            data = z.read(i) if not i.is_dir() else b""
            name = i.filename
            if name == "MiSTer_online":
                data += b"next release"
            if name.startswith("_Netplay/_Cores/NES_netplay_"):
                name, data = "_Netplay/_Cores/NES_netplay_29991231.rbf", data + b"next"
            if not i.is_dir():
                o.writestr(name, data)


class Release:
    latest = None
    dirs = {}
    dist = b""


class Proxy(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_GET(self):
        u = urllib.parse.urlsplit(self.path)
        p = u.path
        body = None
        if u.hostname == HOST and p == "/distribution/db.json.zip":
            body = Release.dist
        elif u.hostname == HOST and p.startswith("/%s/releases/latest/download/" % REPO):
            f = os.path.join(Release.dirs[Release.latest], os.path.basename(p))
            body = open(f, "rb").read() if os.path.isfile(f) else None
        elif u.hostname == HOST and p.startswith("/%s/releases/download/" % REPO):
            ver, name = p.split("/")[-2:]
            f = os.path.join(Release.dirs.get(ver, "/nonexistent"), name)
            body = open(f, "rb").read() if os.path.isfile(f) else None
        if body is None:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def run_downloader(dl, sd, port, work):
    env = {k: v for k, v in os.environ.items() if not k.lower().endswith("_proxy")}
    env.update({"PC_LAUNCHER": os.path.join(sd, "downloader_pc_launcher.py"), "HTTP_PROXY": "http://127.0.0.1:%d" % port,
                "http_proxy": "http://127.0.0.1:%d" % port, "ALLOW_REBOOT": "0", "UPDATE_LINUX": "false",
                "PYTHONUTF8": "1", "LOGLEVEL": ""})
    r = subprocess.run([sys.executable, "-s", os.path.join(dl, "src", "__main__.py")], cwd=work, env=env,
                       capture_output=True, text=True, timeout=600)
    with open(os.path.join(work, "downloader.log"), "a") as f:
        f.write(r.stdout + r.stderr)
    return r.returncode


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    kit, ver = os.path.abspath(sys.argv[1]), sys.argv[2]
    dl = downloader_src()
    work = tempfile.mkdtemp(prefix="test_update_db_")
    try:
        # 1. the kit's drop-in
        with zipfile.ZipFile(kit) as z:
            if "downloader_misternetplay.ini" in z.namelist():
                ini = z.read("downloader_misternetplay.ini").decode()
                lines = [l.strip() for l in ini.splitlines() if l.strip()]
                check(lines[0] == "[misternetplay]" and any(
                    l.startswith("db_url = https://github.com/") and l.endswith("/releases/latest/download/netplay_db.json.zip") for l in lines),
                    "the kit's downloader_misternetplay.ini points at the latest release's database")
            else:
                print("(the kit has no downloader_misternetplay.ini: not a release kit)")

        nk = os.path.join(work, "next-kit.zip")
        next_kit(kit, nk)
        nver = "v99.0"
        Release.dirs = {ver: os.path.join(work, "rel", ver), nver: os.path.join(work, "rel", nver)}
        assets(kit, ver, Release.dirs[ver], 1764000000)
        assets(nk, nver, Release.dirs[nver], 1764100000)
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, "w") as z:
            z.writestr("db.json", json.dumps({"v": 1, "db_id": "distribution_mister", "timestamp": 1, "files": {}, "folders": {}}))
        Release.dist = buf.getvalue()
        Release.latest = ver
        srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Proxy)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        port = srv.server_address[1]

        sd = os.path.join(work, "sd")
        os.makedirs(sd)
        open(os.path.join(sd, "downloader_pc_launcher.py"), "w").close()
        with open(os.path.join(sd, "downloader.ini"), "w") as f:
            f.write("[distribution_mister]\ndb_url = http://%s/distribution/db.json.zip\n" % HOST)
        with open(os.path.join(sd, "downloader_misternetplay.ini"), "w") as f:
            f.write("[misternetplay]\ndb_url = http://%s/%s/releases/latest/download/netplay_db.json.zip\n" % (HOST, REPO))
        own = {"MiSTer": b"the official MiSTer binary", "MiSTer.ini": b"[MiSTer]\nvideo_mode=8\n", "netplay.ini": b"server=example\nkey=k\n"}
        for n, b in own.items():
            with open(os.path.join(sd, n), "wb") as f:
                f.write(b)

        def player_kept(when):
            check(all(open(os.path.join(sd, n), "rb").read() == b for n, b in own.items()),
                  when + ": MiSTer, MiSTer.ini and netplay.ini as they were")

        # 2. the first run
        rc = run_downloader(dl, sd, port, work)
        want = kit_files(kit)
        got = {p: md5(os.path.join(sd, p)) for p in want if os.path.isfile(os.path.join(sd, p))}
        check(rc == 0, "downloader ends well (exit %d)" % rc)
        check(got == want, "every kit file installed as in the kit (%d of %d)" % (len(got), len(want)))
        player_kept("the first run")

        # 3. the next release
        Release.latest = nver
        rc = run_downloader(dl, sd, port, work)
        nwant = kit_files(nk)
        ngot = {p: md5(os.path.join(sd, p)) for p in nwant if os.path.isfile(os.path.join(sd, p))}
        old_nes = [p for p in want if p.startswith("_Netplay/_Cores/NES_netplay_")]
        check(rc == 0, "the next release: downloader ends well (exit %d)" % rc)
        check(ngot == nwant, "the next release's files installed (%d of %d)" % (len(ngot), len(nwant)))
        check(old_nes and not any(os.path.exists(os.path.join(sd, p)) for p in old_nes), "the older NES core is gone")
        player_kept("the next release")

        # 4. the drop-in removed: nothing more from the release
        os.remove(os.path.join(sd, "downloader_misternetplay.ini"))
        Release.latest = ver
        rc = run_downloader(dl, sd, port, work)
        check(md5(os.path.join(sd, "MiSTer_online")) == nwant["MiSTer_online"], "without the drop-in: MiSTer_online not changed again")
        player_kept("without the drop-in")
        srv.shutdown()
    finally:
        if fails:
            print("downloader's output: " + os.path.join(work, "downloader.log"))
        else:
            shutil.rmtree(work, ignore_errors=True)
    print("%s test_update_db: %d failed" % ("FAIL" if fails else "PASS", fails))
    sys.exit(1 if fails else 0)


if __name__ == "__main__":
    main()
