"""Kleine terminal-emulator + ANSI->HTML-omzetter voor de README-screenshots.

Alleen standaardbibliotheek. Ondersteunt wat de Bubble Tea-renderer gebruikt:
cursorbewegingen (CUP/CUU/CUD/CUF/CUB/CHA/VPA/HPA/CNL/CPL), wissen (ED/EL/ECH),
invoegen/verwijderen (ICH/DCH/IL/DL), scrollgebied (DECSTBM, SU/SD, IND/RI),
herhalen (REP), SGR (16, 256 en 24-bit kleuren, vet, cursief, onderstreept,
invers, gedimd), alt-screen (?1049/?47/?1047) en tabs. OSC/DCS/APC worden genegeerd.

Gebruik als module: t = Term(cols, rows); t.feed(text); html = t.to_html().
"""
import html
import re
import unicodedata

PALETTE16 = [
    "#1d1f21", "#cc6666", "#8fbf6a", "#e6c06a", "#6f9fdc", "#b88fd8", "#6cc5c0", "#c5c8c6",
    "#6c7178", "#ff7b72", "#a8e07a", "#ffd479", "#8ab8ff", "#d6a8ff", "#8ee6e0", "#f2f2f2",
]
DEFAULT_FG = "#d4d4d4"
DEFAULT_BG = "#14161b"


def xterm256(n):
    if n < 16:
        return PALETTE16[n]
    if n < 232:
        n -= 16
        lv = [0, 95, 135, 175, 215, 255]
        return "#%02x%02x%02x" % (lv[n // 36], lv[(n // 6) % 6], lv[n % 6])
    v = 8 + (n - 232) * 10
    return "#%02x%02x%02x" % (v, v, v)


def char_width(ch):
    if unicodedata.combining(ch):
        return 0
    return 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1


def mix(a, b, t):
    ca = [int(a[i:i + 2], 16) for i in (1, 3, 5)]
    cb = [int(b[i:i + 2], 16) for i in (1, 3, 5)]
    return "#%02x%02x%02x" % tuple(round(x + (y - x) * t) for x, y in zip(ca, cb))


class Attr:
    __slots__ = ("fg", "bg", "bold", "dim", "italic", "under", "inverse")

    def __init__(self):
        self.reset()

    def reset(self):
        self.fg = None
        self.bg = None
        self.bold = self.dim = self.italic = self.under = self.inverse = False

    def copy(self):
        a = Attr()
        for k in self.__slots__:
            setattr(a, k, getattr(self, k))
        return a

    def key(self):
        return tuple(getattr(self, k) for k in self.__slots__)


BLANK = Attr()


class Screen:
    def __init__(self, cols, rows):
        self.cols, self.rows = cols, rows
        self.grid = [self.blank_row() for _ in range(rows)]

    def blank_row(self, attr=None):
        a = attr.copy() if attr is not None else Attr()
        a.fg = None
        a.bold = a.dim = a.italic = a.under = a.inverse = False  # wissen houdt alleen de achtergrond
        return [[" ", a] for _ in range(self.cols)]


class Term:
    def __init__(self, cols, rows):
        self.cols, self.rows = cols, rows
        self.main = Screen(cols, rows)
        self.alt = Screen(cols, rows)
        self.scr = self.main
        self.x = self.y = 0
        self.attr = Attr()
        self.top, self.bot = 0, rows - 1
        self.saved = (0, 0, Attr())
        self.last = " "
        self.wrapnext = False
        self.buf = ""
        self.unknown = set()

    # --- hulpfuncties ---
    def blank_cell(self):
        a = self.attr.copy()
        a.fg = None
        a.bold = a.dim = a.italic = a.under = a.inverse = False
        return [" ", a]

    def scroll_up(self, n=1, top=None, bot=None):
        top = self.top if top is None else top
        bot = self.bot if bot is None else bot
        g = self.scr.grid
        for _ in range(n):
            del g[top]
            g.insert(bot, [self.blank_cell() for _ in range(self.cols)])

    def scroll_down(self, n=1, top=None, bot=None):
        top = self.top if top is None else top
        bot = self.bot if bot is None else bot
        g = self.scr.grid
        for _ in range(n):
            del g[bot]
            g.insert(top, [self.blank_cell() for _ in range(self.cols)])

    def linefeed(self):
        if self.y == self.bot:
            self.scroll_up()
        elif self.y < self.rows - 1:
            self.y += 1

    def put(self, ch):
        w = char_width(ch)
        if w == 0:
            return
        if self.wrapnext or self.x + w > self.cols:
            self.x = 0
            self.linefeed()
            self.wrapnext = False
        row = self.scr.grid[self.y]
        row[self.x] = [ch, self.attr.copy()]
        if w == 2 and self.x + 1 < self.cols:
            row[self.x + 1] = ["", self.attr.copy()]
        self.last = ch
        self.x += w
        if self.x >= self.cols:
            self.x = self.cols - 1
            self.wrapnext = True

    def clamp(self):
        self.x = max(0, min(self.cols - 1, self.x))
        self.y = max(0, min(self.rows - 1, self.y))
        self.wrapnext = False

    # --- invoer ---
    def feed(self, data):
        s = self.buf + data
        self.buf = ""
        i, n = 0, len(s)
        while i < n:
            c = s[i]
            if c == "\x1b":
                if i + 1 >= n:
                    self.buf = s[i:]
                    return
                c2 = s[i + 1]
                if c2 == "[":
                    m = re.compile(r"\x1b\[([\x30-\x3f]*)([\x20-\x2f]*)([\x40-\x7e])").match(s, i)
                    if not m:
                        self.buf = s[i:]
                        return
                    self.csi(m.group(1), m.group(2), m.group(3))
                    i = m.end()
                    continue
                if c2 in "]PX^_":  # OSC/DCS/SOS/PM/APC tot ST of BEL
                    j = i + 2
                    while j < n:
                        if s[j] == "\x07":
                            j += 1
                            break
                        if s[j] == "\x1b" and j + 1 < n and s[j + 1] == "\\":
                            j += 2
                            break
                        j += 1
                    else:
                        self.buf = s[i:]
                        return
                    i = j
                    continue
                if c2 in "()*+":
                    i += 3
                    continue
                if c2 == "7":
                    self.saved = (self.x, self.y, self.attr.copy())
                elif c2 == "8":
                    self.x, self.y, a = self.saved
                    self.attr = a.copy()
                elif c2 == "D":
                    self.linefeed()
                elif c2 == "E":
                    self.x = 0
                    self.linefeed()
                elif c2 == "M":
                    if self.y == self.top:
                        self.scroll_down()
                    elif self.y > 0:
                        self.y -= 1
                elif c2 == "c":
                    self.__init__(self.cols, self.rows)
                i += 2
                continue
            if c == "\r":
                self.x = 0
                self.wrapnext = False
            elif c == "\n" or c == "\x0b" or c == "\x0c":
                self.linefeed()
                self.wrapnext = False
            elif c == "\b":
                self.x = max(0, self.x - 1)
                self.wrapnext = False
            elif c == "\t":
                self.x = min(self.cols - 1, (self.x // 8 + 1) * 8)
            elif c < " " or c == "\x7f":
                pass
            else:
                self.put(c)
            i += 1

    def csi(self, priv, inter, final):
        if priv.startswith(("?", ">", "<", "=")):
            p = priv[1:]
            if priv[0] == "?" and final in "hl":
                for mode in p.split(";"):
                    if mode in ("1049", "47", "1047"):
                        on = final == "h"
                        if on and self.scr is not self.alt:
                            if mode == "1049":
                                self.saved = (self.x, self.y, self.attr.copy())
                            self.alt = Screen(self.cols, self.rows)
                            self.scr = self.alt
                        elif not on and self.scr is self.alt:
                            self.scr = self.main
                            if mode == "1049":
                                self.x, self.y, a = self.saved
            return
        args = [int(a) if a.isdigit() else None for a in re.split("[;:]", priv)] if priv else []
        sub = priv  # voor SGR met ':' als scheidingsteken

        def a(k, d=1):
            v = args[k] if k < len(args) else None
            return d if v is None or v == 0 and d == 1 else v

        g = self.scr.grid
        if inter:
            return
        if final in "Hf":
            self.y, self.x = a(0) - 1, a(1) - 1
            self.clamp()
        elif final == "A":
            self.y = max(self.top if self.y >= self.top else 0, self.y - a(0)); self.wrapnext = False
        elif final == "B":
            self.y = min(self.bot if self.y <= self.bot else self.rows - 1, self.y + a(0)); self.wrapnext = False
        elif final in "Ca":
            self.x += a(0); self.clamp()
        elif final == "D":
            self.x -= a(0); self.clamp()
        elif final == "E":
            self.y += a(0); self.x = 0; self.clamp()
        elif final == "F":
            self.y -= a(0); self.x = 0; self.clamp()
        elif final in "G`":
            self.x = a(0) - 1; self.clamp()
        elif final == "d":
            self.y = a(0) - 1; self.clamp()
        elif final == "J":
            m = args[0] if args and args[0] is not None else 0
            if m == 0:
                for xx in range(self.x, self.cols):
                    g[self.y][xx] = self.blank_cell()
                for yy in range(self.y + 1, self.rows):
                    g[yy] = [self.blank_cell() for _ in range(self.cols)]
            elif m == 1:
                for yy in range(0, self.y):
                    g[yy] = [self.blank_cell() for _ in range(self.cols)]
                for xx in range(0, self.x + 1):
                    g[self.y][xx] = self.blank_cell()
            else:
                for yy in range(self.rows):
                    g[yy] = [self.blank_cell() for _ in range(self.cols)]
        elif final == "K":
            m = args[0] if args and args[0] is not None else 0
            rng = range(self.x, self.cols) if m == 0 else range(0, self.x + 1) if m == 1 else range(self.cols)
            for xx in rng:
                g[self.y][xx] = self.blank_cell()
        elif final == "X":
            for xx in range(self.x, min(self.cols, self.x + a(0))):
                g[self.y][xx] = self.blank_cell()
        elif final == "@":
            row = g[self.y]
            for _ in range(a(0)):
                row.insert(self.x, self.blank_cell())
                row.pop()
        elif final == "P":
            row = g[self.y]
            for _ in range(a(0)):
                row.pop(self.x)
                row.append(self.blank_cell())
        elif final == "L":
            if self.top <= self.y <= self.bot:
                self.scroll_down(a(0), top=self.y)
        elif final == "M":
            if self.top <= self.y <= self.bot:
                self.scroll_up(a(0), top=self.y)
        elif final == "S":
            self.scroll_up(a(0))
        elif final == "T":
            self.scroll_down(a(0))
        elif final == "b":
            for _ in range(a(0)):
                self.put(self.last)
        elif final == "r":
            t = args[0] if args and args[0] else 1
            b = args[1] if len(args) > 1 and args[1] else self.rows
            self.top, self.bot = t - 1, b - 1
            self.x = self.y = 0
        elif final == "m":
            self.sgr(sub)
        elif final == "s":
            self.saved = (self.x, self.y, self.attr.copy())
        elif final == "u":
            self.x, self.y, at = self.saved
        elif final in "hlnctq":
            pass
        else:
            self.unknown.add(final)

    def sgr(self, p):
        parts = [int(x) if x.isdigit() else 0 for x in re.split("[;:]", p)] if p else [0]
        i = 0
        A = self.attr
        while i < len(parts):
            v = parts[i]
            if v == 0:
                A.reset()
            elif v == 1:
                A.bold = True
            elif v == 2:
                A.dim = True
            elif v == 3:
                A.italic = True
            elif v in (4, 21):
                A.under = True
            elif v == 7:
                A.inverse = True
            elif v == 22:
                A.bold = A.dim = False
            elif v == 23:
                A.italic = False
            elif v == 24:
                A.under = False
            elif v == 27:
                A.inverse = False
            elif 30 <= v <= 37:
                A.fg = PALETTE16[v - 30]
            elif 90 <= v <= 97:
                A.fg = PALETTE16[v - 90 + 8]
            elif 40 <= v <= 47:
                A.bg = PALETTE16[v - 40]
            elif 100 <= v <= 107:
                A.bg = PALETTE16[v - 100 + 8]
            elif v == 39:
                A.fg = None
            elif v == 49:
                A.bg = None
            elif v in (38, 48, 58):
                mode = parts[i + 1] if i + 1 < len(parts) else 0
                col = None
                if mode == 5 and i + 2 < len(parts):
                    col = xterm256(parts[i + 2]); i += 2
                elif mode == 2 and i + 4 < len(parts):
                    col = "#%02x%02x%02x" % tuple(parts[i + 2:i + 5]); i += 4
                i += 1
                if v == 38:
                    A.fg = col
                elif v == 48:
                    A.bg = col
            i += 1

    # --- uitvoer ---
    def to_html(self, title="terminal", font_px=14):
        out = []
        for row in self.scr.grid:
            spans, cur, cur_attr, txt = [], None, None, []
            for ch, at in row:
                if ch == "":
                    continue
                k = at.key()
                if txt and k != cur:
                    spans.append(self.span(cur_attr, "".join(txt)))
                    txt = []
                if not txt:
                    cur, cur_attr = k, at
                txt.append(ch)
            if txt:
                spans.append(self.span(cur_attr, "".join(txt)))
            out.append('<div class="r">' + "".join(spans) + "</div>")
        lh = round(font_px * 1.3)
        return f"""<!DOCTYPE html><html><head><meta charset="utf-8"><title>{html.escape(title)}</title>
<style>
html,body{{margin:0;background:#0d0f13}}
.t{{display:inline-block;margin:14px;padding:12px 14px;background:{DEFAULT_BG};color:{DEFAULT_FG};
border-radius:8px;box-shadow:0 0 0 1px #2a2e37;
font-family:'JetBrainsMono Nerd Font Mono','JetBrainsMono Nerd Font','JetBrains Mono','DejaVu Sans Mono',monospace;
font-size:{font_px}px;font-variant-ligatures:none}}
.r{{height:{lh}px;line-height:{lh}px;white-space:pre}}
.r span{{display:inline-block;height:{lh}px;vertical-align:top}}
</style></head><body><div class="t">{''.join(out)}</div></body></html>"""

    @staticmethod
    def span(at, text):
        fg, bg = at.fg or DEFAULT_FG, at.bg
        if at.inverse:
            fg, bg = (bg or DEFAULT_BG), (at.fg or DEFAULT_FG)
        st = [f"color:{fg}"]
        if bg:
            st.append(f"background:{bg}")
        if at.bold:
            st.append("font-weight:700")
        if at.dim:
            st[0] = "color:" + mix(fg, bg or DEFAULT_BG, 0.45)
        if at.italic:
            st.append("font-style:italic")
        if at.under:
            st.append("text-decoration:underline")
        return f'<span style="{";".join(st)}">{html.escape(text)}</span>'
