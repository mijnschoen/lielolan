#!/usr/bin/env python3
"""Maakt de README-screenshots van de CS2-TUI en van de handboeksectie #cs2-stats.

Wat het doet (alles in een tijdelijke werkmap, niets in de repo behalve de PNG's):
1. bouwt de linux-binary van lielolan-cs2 en cmd/fakercon (Go via mise) in de werkmap;
2. schrijft een lielo-cs2.ini met teamnamen, start fakercon (nep-RCON) en start de
   echte TUI in een pseudo-terminal van vaste grootte (TERM=xterm-256color, truecolor);
3. post de fixture internal/logline/testdata/match1.http.txt naar de logontvanger,
   zodat Live en Statistieken echte cijfers tonen;
4. stuurt toetsen (F1, F2, F3, F7, F5), legt na elke wissel het scherm vast via
   term.py (eigen terminal-emulator -> HTML) en rendert dat met headless Chromium;
5. maakt een screenshot van het begin van de handboeksectie #cs2-stats (1280 breed);
6. sluit de tool (Q) en fakercon netjes af.

Gebruik (vanuit de projectroot):
    python3 cs2-tui/tools/screenshots/capture.py --work /tmp/ergens --out docs/screenshots
Vereist: mise + Go (zie mise.toml), python3, /usr/bin/chromium.
"""
import argparse
import fcntl
import os
import pty
import select
import shutil
import signal
import struct
import subprocess
import sys
import termios
import threading
import time
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from term import Term  # noqa: E402

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
SRC = os.path.join(ROOT, "cs2-tui", "src")
FIXT = os.path.join(SRC, "internal", "logline", "testdata")
COLS, ROWS = 120, 32
FONT = 14
CHROMIUM = "/usr/bin/chromium"

KEYS = {
    "F1": "\x1bOP", "F2": "\x1bOQ", "F3": "\x1bOR", "F4": "\x1bOS",
    "F5": "\x1b[15~", "F6": "\x1b[17~", "F7": "\x1b[18~",
    "Right": "\x1b[C", "Left": "\x1b[D", "Down": "\x1b[B", "Up": "\x1b[A",
}

# (bestandsnaam, toetsen, wachttijd in s). None = geen screenshot (alleen toetsen).
SHOTS = [
    ("tui-bediening.png", ["F1"], 1.5),
    ("tui-live.png", ["F2"], 1.5),
    (None, ["F3"], 1.0),
    ("tui-statistieken.png", ["Right", "Right", "Right", "Right"], 1.5),  # soort: weekend
    ("tui-stemming.png", ["F7"], 1.5),
    ("tui-instellingen.png", ["F5"], 1.5),
]


def build(work):
    for name, pkg in (("lielolan-cs2-linux", "./cmd/lielolan-cs2"), ("fakercon", "./cmd/fakercon")):
        ver = subprocess.run(["git", "describe", "--always"], cwd=SRC, capture_output=True, text=True).stdout.strip()
        ldflags = "-s -w -X main.version=" + time.strftime("%Y%m%d") + "-" + (ver or "onbekend")
        subprocess.run(["mise", "exec", "--", "go", "build", "-trimpath", "-ldflags", ldflags,
                        "-o", os.path.join(work, name), pkg],
                       cwd=SRC, check=True, env=dict(os.environ, CGO_ENABLED="0"))


def chromium_shot(html_path, png_path, w, h, frag=""):
    subprocess.run([CHROMIUM, "--headless=new", "--disable-gpu", "--hide-scrollbars",
                    "--force-device-scale-factor=1", f"--window-size={w},{h}",
                    f"--screenshot={png_path}", "file://" + html_path + frag],
                   check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def post_fixture(port, secret):
    text = open(os.path.join(FIXT, "match1.http.txt"), encoding="utf-8").read()
    bodies = [b.strip("\n") + "\n" for b in text.split("--- POST ---") if b.strip()]
    for b in bodies:
        req = urllib.request.Request(f"http://127.0.0.1:{port}/log/{secret}", data=b.encode(), method="POST")
        urllib.request.urlopen(req, timeout=5).read()
    return len(bodies)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--work", required=True, help="tijdelijke werkmap (buiten de repo)")
    ap.add_argument("--out", required=True, help="map voor de PNG's")
    ap.add_argument("--keep-html", action="store_true")
    args = ap.parse_args()
    work, out = os.path.abspath(args.work), os.path.abspath(args.out)
    os.makedirs(out, exist_ok=True)
    if os.path.isdir(work):
        shutil.rmtree(work)
    os.makedirs(os.path.join(work, "logs"))
    shutil.copy(os.path.join(FIXT, "match1.log"), os.path.join(work, "logs"))
    build(work)

    rport, lport, pw, secret = 27515, 27580, "geheim99", "readme"
    ini = os.path.join(work, "lielo-cs2.ini")
    with open(ini, "w", newline="") as f:
        f.write("\r\n".join([
            "Server=127.0.0.1", f"Port={rport}", f"Password={pw}",
            "Team1=Oude Rotten", "Team2=Jonge Honden",
            f"ListenPort={lport}", "ListenHost=127.0.0.1", f"Secret={secret}", "Rol=stats", ""]))

    fake = subprocess.Popen([os.path.join(work, "fakercon"), "-port", str(rport), "-password", pw],
                            stdout=open(os.path.join(work, "fakercon.out"), "w"), stderr=subprocess.STDOUT)
    pid, fd = pty.fork()
    if pid == 0:
        os.chdir(work)
        env = dict(os.environ, TERM="xterm-256color", COLORTERM="truecolor", LANG="C.UTF-8")
        os.execve(os.path.join(work, "lielolan-cs2-linux"),
                  ["lielolan-cs2-linux", "--config", "lielo-cs2.ini"], env)
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
    os.kill(pid, signal.SIGWINCH)

    term = Term(COLS, ROWS)
    lock = threading.Lock()
    raw = open(os.path.join(work, "tui.raw"), "wb")
    stop = threading.Event()

    def reader():
        import codecs
        dec = codecs.getincrementaldecoder("utf-8")("replace")
        while not stop.is_set():
            r, _, _ = select.select([fd], [], [], 0.1)
            if not r:
                continue
            try:
                data = os.read(fd, 65536)
            except OSError:
                break
            if not data:
                break
            raw.write(data)
            with lock:
                term.feed(dec.decode(data))

    th = threading.Thread(target=reader, daemon=True)
    th.start()
    try:
        time.sleep(2.5)
        n = post_fixture(lport, secret)
        print(f"fixture gepost ({n} bodies)")
        time.sleep(1.5)
        w = COLS * FONT * 0.6 + 2 * (14 + 14) + 4
        h = ROWS * round(FONT * 1.3) + 2 * (12 + 14) + 4
        for name, keys, wait in SHOTS:
            for k in keys:
                os.write(fd, KEYS.get(k, k).encode())
                time.sleep(0.3)
            time.sleep(wait)
            if not name:
                continue
            with lock:
                page = term.to_html(title=name, font_px=FONT)
            hp = os.path.join(work, name.replace(".png", ".html"))
            open(hp, "w", encoding="utf-8").write(page)
            chromium_shot(hp, os.path.join(out, name), int(w), int(h))
            print("gemaakt:", os.path.join(out, name))
        os.write(fd, b"q")
        time.sleep(1.5)
    finally:
        stop.set()
        try:
            os.kill(pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
        try:
            os.waitpid(pid, 0)
        except ChildProcessError:
            pass
        fake.terminate()
        fake.wait(timeout=5)
        raw.close()
        if term.unknown:
            print("onbekende CSI-reeksen:", sorted(term.unknown))

    # Handboeksectie: het bovenste deel van #cs2-stats op 1280 breed.
    # Scrollen naar het anker levert in headless Chromium een leeg beeld op; daarom een kopie
    # zonder Google Fonts (geen netwerk) waarin alles vóór de sectie (behalve de nav) verborgen is.
    page = open(os.path.join(ROOT, "lielolan", "index.html"), encoding="utf-8").read()
    page = "\n".join(l for l in page.split("\n") if "fonts.googleapis" not in l and "fonts.gstatic" not in l)
    hide = ("<script>(function(){var e=document.getElementById('cs2-stats');"
            "for(var p=e.previousElementSibling;p;p=p.previousElementSibling)"
            "if(p.tagName!=='NAV')p.style.display='none';})();</script>")
    i = page.rindex("</body>")
    hb = os.path.join(work, "handboek.html")
    open(hb, "w", encoding="utf-8").write(page[:i] + hide + page[i:])
    chromium_shot(hb, os.path.join(out, "handboek-cs2-stats.png"), 1280, 900)
    print("gemaakt:", os.path.join(out, "handboek-cs2-stats.png"))

if __name__ == "__main__":
    main()
