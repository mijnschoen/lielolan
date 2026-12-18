#!/usr/bin/env bash
# Zet dist/lielolan-cs2.zip om naar ../lielolan/lielolan-cs2.zip.b64 (één regel base64)
# voor het handboek-artifact. Bouw eerst de zip: ./build.sh all (of ./build.sh zip).
set -euo pipefail
cd "$(dirname "$0")"
zip=dist/lielolan-cs2.zip
out=../lielolan/lielolan-cs2.zip.b64
[[ -f $zip ]] || { echo "geen $zip; draai eerst ./build.sh all" >&2; exit 1; }
base64 -w0 "$zip" > "$out.tmp"
mv "$out.tmp" "$out"
ls -l "$zip" "$out"
