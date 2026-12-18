# Stap 0 – setup (18-12-2026, director)
## Gebouwd
- Go 1.27.5 via mise; `mise.toml` in de projectroot (`[tools] go = "1.27"`). Gebruik `mise exec -- go ...` (of activeer mise in de shell).
- Module `lielolan/cs2tui` in `cs2-tui/src`; afhankelijkheden: `charm.land/bubbletea/v2` v2.4.1, `charm.land/lipgloss/v2` v2.1.1, `charm.land/bubbles/v2` v2.2.2 (+ indirecte). Module-cache staat lokaal; geen nieuwe downloads nodig.
- Skelet: `cmd/lielolan-cs2/main.go` (mini Bubble Tea v2-app, `--version`), lege pakketten `internal/{logline,store,ingest,stats,rcon,presets,presets/gen,control,server,vote,export,ui,config}` met alleen `doc.go`.
- `cs2-tui/build.sh [test|windows|linux|all]`: vet + test + `dist/lielolan-cs2.exe` (GOOS=windows, CGO uit, -s -w, versie via -ldflags `main.version`).
## Testen
- `cd cs2-tui && ./build.sh` → windows-exe 4,6 MB (PE32+ console x86-64), linux-build `--version` werkt.
## Beslissingen
- Bubble Tea v2-API: `View() tea.View` (`tea.NewView(s)`), toetsen via `tea.KeyPressMsg`.
- Geen `teatest` (niet in de goedgekeurde modules): test Update-logica direct.
- `dist/` staat niet in git.
## Open punten
- Stap 1 kan starten (zie DIRECTOR.md).
