#!/usr/bin/env python3
"""Bouwt lielolan/index.html uit page.src.html + LieLoLan-CS2.bat (zelfde stappen als in CLAUDE.md).

- normaliseert de .bat naar CRLF en controleert dat hij ASCII is;
- injecteert de .bat op @@BAT@@ en schrijft index.html;
- controleert de JS-syntaxis van het hoofdscript met `node --check` (als node er is).
"""
import os
import re
import shutil
import subprocess
import sys
import tempfile

here = os.path.dirname(os.path.abspath(__file__))
os.chdir(here)

s = open('LieLoLan-CS2.bat', newline='').read().replace('\r\n', '\n')
assert all(ord(c) < 128 for c in s), 'bat moet ASCII zijn'
assert '</script' not in s.lower() and '<!--' not in s
open('LieLoLan-CS2.bat', 'w', newline='').write(s.replace('\n', '\r\n'))
src = open('page.src.html').read()
assert '@@BAT@@' in src, 'placeholder @@BAT@@ ontbreekt in page.src.html'
open('index.html', 'w').write(src.replace('@@BAT@@', '\n' + s))
print('index.html gebouwd')

# JS-check: het <script>-blok (zonder attributen) waarvan de inhoud met { begint.
blocks = [b for b in re.findall(r'<script>(.*?)</script>', src, re.S) if b.lstrip().startswith('{')]
if len(blocks) != 1:
    sys.exit(f'hoofdscript niet eenduidig gevonden ({len(blocks)} kandidaten)')
if shutil.which('node') is None:
    print('let op: node ontbreekt, JS-check overgeslagen', file=sys.stderr)
else:
    with tempfile.NamedTemporaryFile('w', suffix='.js', delete=False) as f:
        f.write(blocks[0])
    try:
        subprocess.run(['node', '--check', f.name], check=True)
    finally:
        os.unlink(f.name)
    print('JS-syntaxis ok')
