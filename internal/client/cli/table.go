package cli

import (
	"fmt"
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"golang.org/x/term"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

var (
	plain     = lipgloss.NewStyle()
	bold      = plain.Bold(true)
	dim       = plain.Faint(true)
	highlight = bold.Foreground(lipgloss.Color("6"))
)

type column struct {
	title string
	style lipgloss.Style
}

func (a *app) printTable(title string, columns []column, rows [][]string) {
	headers := make([]string, len(columns))
	for i, c := range columns {
		headers[i] = c.title
	}
	for _, row := range rows {
		for i := range row {
			row[i] = api.Printable(row[i])
		}
	}
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(dim).
		Headers(headers...).
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return bold.Padding(0, 1)
			}
			return columns[col].style.Padding(0, 1)
		})
	text := t.Render()
	// Wrap tables that do not fit, but only on terminals: scripts want full lines.
	if f, ok := a.out.(*os.File); ok {
		if width, _, err := term.GetSize(int(f.Fd())); err == nil && lipgloss.Width(text) > width {
			text = t.Width(width).Render()
		}
	}
	fmt.Fprintln(a.out, plain.Italic(true).Render(api.PrintableLine(title)))
	fmt.Fprintln(a.out, text)
}

// or returns s, or "?" if it is empty.
func or(s string) string {
	if s == "" {
		return "?"
	}
	return s
}
