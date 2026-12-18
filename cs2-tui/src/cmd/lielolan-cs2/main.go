// lielolan-cs2: TUI voor de CS2-server van de LieLoLan (zie cs2-tui/PLAN.md).
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"lielolan/cs2tui/internal/ui"
)

// version wordt bij het bouwen gezet via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("lielolan-cs2", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "pad naar lielo-cs2.ini (standaard naast de exe of in de werkmap)")
	dataDir := fs.String("data", "", "datamap (standaard lielolan-data naast de ini)")
	headless := fs.Bool("headless", false, "zonder TUI draaien: logontvanger + opslag, scorebord naar de uitvoer")
	interval := fs.Duration("interval", 10*time.Second, "bij --headless: hoe vaak het scorebord hooguit wordt getoond")
	printStats := fs.Bool("print-stats", false, "scorebord en weekendtotalen tonen en stoppen (geen server-contact)")
	importDir := fs.String("import", "", "logbestanden (*.log) uit deze map inlezen bij de start")
	showVersion := fs.Bool("version", false, "versie tonen")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ui.Version = version
	if *showVersion {
		fmt.Println("lielolan-cs2", version)
		return 0
	}
	o := ui.Options{ConfigPath: *cfgPath, DataDir: *dataDir}
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		o.ExeDir = filepath.Dir(exe)
	}
	o.WorkDir, _ = os.Getwd()
	if *printStats {
		o.NoServerLogs, o.NoLogSetup = true, true
	}
	tui := !*printStats && !*headless
	app, err := ui.NewApp(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fout:", err)
		if tui {
			waitEnter()
		}
		return 1
	}
	defer app.Close()
	if *importDir != "" {
		if _, err := app.ImportDir(*importDir); err != nil {
			fmt.Fprintln(os.Stderr, "Fout bij inlezen:", err)
		}
	}

	switch {
	case *printStats:
		m, _ := app.Rebuild(true)
		fmt.Print(ui.BoardText(m))
		fmt.Println()
		fmt.Println(ui.WeekendText(m))
		return 0
	case *headless:
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		fmt.Printf("LieLoLan CS2 %s zonder TUI. Instellingen: %s, data: %s. Stoppen met Ctrl+C.\n", version, app.CfgPath, app.DataDir)
		ui.RunHeadless(ctx, app, os.Stdout, *interval)
		return 0
	}

	app.Start()
	if _, err := tea.NewProgram(ui.NewModel(app)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Fout:", err)
		waitEnter()
		return 1
	}
	fmt.Println("LieLoLan CS2 gestopt. De CS2-server (als die draait) blijft draaien.")
	return 0
}

// waitEnter keeps the window open after a start error, so the message stays
// readable when the exe was started with a double click (Explorer closes the
// console as soon as the process ends). Only when stdin is a console.
func waitEnter() {
	st, err := os.Stdin.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return
	}
	fmt.Fprint(os.Stderr, "Druk op Enter om af te sluiten.")
	bufio.NewReader(os.Stdin).ReadString('\n')
}
