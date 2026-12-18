#!/usr/bin/env bash
# Bouwt en test de LieLoLan CS2-TUI. Gebruik: ./build.sh [test|windows|linux|zip|all]  (standaard: all)
# zip: dist/lielolan-cs2.zip met lielolan-cs2.exe + LEESMIJ.txt (bouwt de exe opnieuw).
# Go komt via mise (zie mise.toml in de projectroot).
set -euo pipefail
cd "$(dirname "$0")/src"
GO="mise exec -- go"
if [[ -z ${VERSION:-} ]]; then
  VERSION="$(date +%Y%m%d)-$(git describe --always --dirty 2>/dev/null || echo onbekend)"
fi
LDFLAGS="-s -w -X main.version=$VERSION"
what="${1:-all}"
if [[ $what == test || $what == all ]]; then
  $GO vet ./...
  $GO test ./...
fi
if [[ $what == windows || $what == zip || $what == all ]]; then
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $GO build -trimpath -ldflags "$LDFLAGS" -o ../dist/lielolan-cs2.exe ./cmd/lielolan-cs2
  ls -l ../dist/lielolan-cs2.exe
fi
if [[ $what == linux || $what == all ]]; then
  CGO_ENABLED=0 $GO build -trimpath -ldflags "$LDFLAGS" -o ../dist/lielolan-cs2-linux ./cmd/lielolan-cs2
fi
if [[ $what == zip || $what == all ]]; then
  python3 -I -c '
import os, sys, zipfile
out, files = sys.argv[1], sys.argv[2:]
with zipfile.ZipFile(out + ".tmp", "w", zipfile.ZIP_DEFLATED) as z:
    for f in files:
        z.write(f, os.path.basename(f))
os.replace(out + ".tmp", out)
' ../dist/lielolan-cs2.zip ../dist/lielolan-cs2.exe ../LEESMIJ.txt
  ls -l ../dist/lielolan-cs2.zip
fi
echo "versie: $VERSION"
