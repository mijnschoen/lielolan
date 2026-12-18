#!/usr/bin/env bash
# Bouwt het LieLoLan-downloadpakket: dist/LieLoLan-<versie>.zip met de map LieLoLan/
# (lielolan-cs2.exe, LieLoLan-CS2.bat, Handboek.html, LEESMIJ.txt) en dist/NOTES-<versie>.md.
#
# Gebruik: release/build-release.sh [versie] [--publish]
#   versie     bijv. v2026.12.19 (standaard: v<datum van vandaag>)
#   --publish  daarna een GitHub-release maken met gh (vraagt niets; alleen als je het zeker weet)
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

version="v$(date +%Y.%m.%d)"
publish=0
for arg in "$@"; do
  case $arg in
    --publish) publish=1 ;;
    -*) echo "onbekende optie: $arg" >&2; exit 2 ;;
    *) version="$arg" ;;
  esac
done
[[ $version =~ ^v[0-9A-Za-z._-]+$ ]] || { echo "ongeldige versie: $version (bijv. v2026.12.19)" >&2; exit 2; }

name="LieLoLan-$version"
dist="$root/dist"
stage="$dist/stage-$version"
pkg="$stage/LieLoLan"
zip="$dist/$name.zip"
notes="$dist/NOTES-$version.md"

echo "== 1. CS2-TUI bouwen (vet, tests, exe) met versie $version"
VERSION="$version" "$root/cs2-tui/build.sh" all

echo "== 2. Handboek bouwen (index.html)"
python3 "$root/lielolan/build-page.py"

echo "== 3. Map samenstellen"
rm -rf "$stage"
mkdir -p "$pkg"
cp "$root/cs2-tui/dist/lielolan-cs2.exe" "$pkg/lielolan-cs2.exe"
cp "$root/lielolan/LieLoLan-CS2.bat" "$pkg/LieLoLan-CS2.bat"
cp "$root/lielolan/index.html" "$pkg/Handboek.html"
# LEESMIJ: versie invullen, UTF-8 met BOM en CRLF (Kladblok).
python3 -I - "$root/release/LEESMIJ.txt" "$pkg/LEESMIJ.txt" "$version" <<'EOF'
import sys
src, out, version = sys.argv[1:]
s = open(src, encoding='utf-8-sig').read().replace('\r\n', '\n').replace('@@VERSIE@@', version)
open(out, 'w', encoding='utf-8-sig', newline='').write(s.replace('\n', '\r\n'))
EOF
sed "s/@@VERSIE@@/$version/g" "$root/release/NOTES-template.md" > "$notes"

echo "== 4. Controles"
python3 -I - "$pkg" "$version" <<'EOF'
import os, sys
pkg, version = sys.argv[1:]
b = open(os.path.join(pkg, 'LieLoLan-CS2.bat'), 'rb').read()
assert all(x < 128 for x in b), '.bat is niet ASCII'
assert b.count(b'\n') == b.count(b'\r\n') > 0, '.bat heeft niet overal CRLF'
t = open(os.path.join(pkg, 'LEESMIJ.txt'), 'rb').read()
assert t.startswith(b'\xef\xbb\xbf'), 'LEESMIJ zonder BOM'
assert t.count(b'\n') == t.count(b'\r\n') > 0, 'LEESMIJ heeft niet overal CRLF'
assert version.encode() in t and b'@@VERSIE@@' not in t, 'versie niet ingevuld in LEESMIJ'
t.decode('utf-8')
h = open(os.path.join(pkg, 'Handboek.html'), encoding='utf-8').read()
assert '@@BAT@@' not in h and 'LieLoLan' in h, 'Handboek.html niet goed gebouwd'
e = open(os.path.join(pkg, 'lielolan-cs2.exe'), 'rb').read()
assert e[:2] == b'MZ', 'exe is geen Windows-programma'
assert version.encode() in e, 'versie zit niet in de exe'
print('bat ASCII+CRLF, LEESMIJ BOM+CRLF, handboek en exe (versie) ok')
EOF
linux_version="$("$root/cs2-tui/dist/lielolan-cs2-linux" --version 2>&1 || true)"
echo "linux-build --version: $linux_version"
[[ $linux_version == *"$version"* ]] || { echo "versie niet gevonden in --version" >&2; exit 1; }

echo "== 5. Zip maken"
mkdir -p "$dist"
python3 -I - "$stage" "$zip" <<'EOF'
import os, sys, zipfile
stage, out = sys.argv[1:]
order = ['LieLoLan/LEESMIJ.txt', 'LieLoLan/lielolan-cs2.exe', 'LieLoLan/LieLoLan-CS2.bat', 'LieLoLan/Handboek.html']
with zipfile.ZipFile(out + '.tmp', 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    z.writestr(zipfile.ZipInfo('LieLoLan/', date_time=zipfile.ZipInfo.from_file(os.path.join(stage, order[0])).date_time), b'')
    for rel in order:
        z.write(os.path.join(stage, rel), rel)
os.replace(out + '.tmp', out)
expected = ['LieLoLan/'] + order
with zipfile.ZipFile(out) as z:
    assert z.testzip() is None, 'zip beschadigd'
    names = z.namelist()
    assert names == expected, f'onverwachte inhoud: {names}'
    for i in z.infolist():
        print(f'{i.file_size:>10}  {i.filename}')
print(f'{os.path.getsize(out):>10}  {os.path.basename(out)} (gecomprimeerd)')
EOF
rm -rf "$stage"
echo "klaar: $zip"
echo "release-notes: $notes"

if (( publish )); then
  echo "== 6. GitHub-release $version"
  gh release create "$version" "$zip" --title "LieLoLan $version" --notes-file "$notes"
fi
