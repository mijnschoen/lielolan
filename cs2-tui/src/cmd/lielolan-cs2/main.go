// lielolan-cs2: TUI voor de CS2-server van de LieLoLan (zie cs2-tui/PLAN.md).
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// version wordt bij het bouwen gezet via -ldflags "-X main.version=...".
var version = "dev"

type model struct{}

func (model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && (k.String() == "q" || k.String() == "ctrl+c") {
		return m, tea.Quit
	}
	return m, nil
}

var title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#2340d8"))

func (model) View() tea.View {
	return tea.NewView(title.Render("LieLoLan CS2") + " " + version + "\n\nSkelet (stap 0). Druk op q om te stoppen.\n")
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	if _, err := tea.NewProgram(model{}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Fout:", err)
		os.Exit(1)
	}
}
