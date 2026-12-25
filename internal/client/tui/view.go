package tui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

const (
	sidebarWidth   = 28 // including its border
	maxStatusLines = 3
	// Lines of the main column besides the messages and the status: header, room
	// title, two borders, input and footer.
	fixedLines = 6
)

var (
	red    = lipgloss.Color("1")
	green  = lipgloss.Color("2")
	yellow = lipgloss.Color("3")
	blue   = lipgloss.Color("4")
	cyan   = lipgloss.Color("6")

	plain = lipgloss.NewStyle()
	bold  = plain.Bold(true)
	dim   = plain.Faint(true)

	sidebarStyle = plain.Border(lipgloss.NormalBorder(), false, true, false, false).BorderForeground(blue)
	historyStyle = plain.Border(lipgloss.RoundedBorder()).BorderForeground(blue).Padding(0, 1)
)

func (m *model) mainWidth() int { return max(m.width-sidebarWidth, 10) }

func (m *model) statusLines() []string {
	if m.status == "" {
		return nil
	}
	lines := strings.Split(ansi.Wrap(m.status, m.mainWidth()-2, ""), "\n")
	return lines[:min(len(lines), maxStatusLines)]
}

// layout resizes the components to the window and the status.
func (m *model) layout() {
	if m.width == 0 {
		return
	}
	m.history.Width = m.mainWidth() - historyStyle.GetHorizontalFrameSize()
	m.history.Height = max(m.height-fixedLines-len(m.statusLines()), 1)
	m.input.Width = m.mainWidth() - 5 // margin, prompt and cursor
	m.search.Width = sidebarWidth - 6
	m.refreshHistory()
}

func (m *model) refreshHistory() {
	m.history.SetContent(m.renderHistory(m.history.Width))
	m.history.GotoBottom()
}

// renderHistory renders the messages of the active room. Consecutive messages
// from the same user share a header.
func (m *model) renderHistory(width int) string {
	messages := m.messages[m.active]
	if len(messages) == 0 {
		return dim.Render("(sem mensagens)")
	}
	var b strings.Builder
	lastUser := ""
	for i, msg := range messages {
		name, nameStyle, textStyle := api.PrintableLine(msg.Sender()), bold.Foreground(cyan), plain
		if msg.UserID == m.me.ID {
			name, nameStyle, textStyle = "Eu", bold.Foreground(green), plain.Foreground(green)
		}
		if i == 0 || msg.UserID != lastUser {
			if i > 0 {
				b.WriteString("\n")
			}
			b.WriteString("  " + nameStyle.Render(name) + "  " + dim.Render(hourMinute(msg.CreatedAt)) + "\n")
			lastUser = msg.UserID
		}
		for line := range strings.SplitSeq(ansi.Wrap(api.Printable(msg.Content), max(width-4, 1), ""), "\n") {
			b.WriteString("    " + textStyle.Render(line) + "\n")
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// hourMinute extracts HH:MM from a timestamp like 2026-03-02T12:01:33Z.
func hourMinute(timestamp string) string {
	if len(timestamp) < 16 {
		return ""
	}
	return timestamp[11:16]
}

// sidebarRow is a line of the sidebar. roomID is empty unless it is a room.
type sidebarRow struct {
	text   string
	roomID string
}

// sidebarRows returns the visible lines of the sidebar.
func (m *model) sidebarRows() []sidebarRow {
	username := api.PrintableLine(m.me.Username)
	if username == "" {
		username = "guest"
	}
	top := []sidebarRow{
		{},
		{text: "  " + bold.Render(username)},
		{text: "  " + m.connectionStatus()},
		{},
	}
	if m.searching {
		top = append(top, sidebarRow{text: " " + m.search.View()}, sidebarRow{})
	}

	filter := ""
	if m.searching {
		filter = m.search.Value()
	}
	rooms := m.matchingRooms(filter)
	var list []sidebarRow
	activeRow := 0
	for i, group := range roomGroups {
		inGroup := slices.DeleteFunc(slices.Clone(rooms), func(r api.Room) bool { return groupIndex(r.Type) != i })
		if len(inGroup) == 0 {
			continue
		}
		list = append(list, sidebarRow{text: " " + dim.Render(group.label)})
		for _, r := range inGroup {
			label := " " + group.icon + " " + api.PrintableLine(r.Name)
			style := plain
			switch {
			case r.ID == m.active:
				style, activeRow = bold.Reverse(true), len(list)
				label += " "
			case m.unread[r.ID]:
				style = bold.Foreground(yellow)
				label += " •"
			}
			label = ansi.Truncate(label, sidebarWidth-3, "…")
			list = append(list, sidebarRow{" " + style.Render(label), r.ID})
		}
	}

	// Scroll the list to keep the active room visible.
	if space := max(m.height-len(top), 1); len(list) > space {
		start := min(max(activeRow-space/2, 0), len(list)-space)
		list = list[start : start+space]
	}
	return append(top, list...)
}

func (m *model) connectionStatus() string {
	if m.connected() {
		return plain.Foreground(green).Render("● connected")
	}
	return plain.Foreground(yellow).Render("○ reconnecting")
}

func (m model) View() string {
	if m.width == 0 {
		return ""
	}
	rows := m.sidebarRows()
	lines := make([]string, len(rows))
	for i, row := range rows {
		lines[i] = ansi.Truncate(row.text, sidebarWidth-1, "")
	}
	sidebar := sidebarStyle.Width(sidebarWidth - 1).Height(m.height).MaxHeight(m.height).Render(strings.Join(lines, "\n"))

	width := m.mainWidth()
	main := []string{
		plain.Width(width).Align(lipgloss.Center).Render(bold.Render("TELCHAT")),
		ansi.Truncate(bold.Render(" # "+m.roomName(m.active)), width, "…"),
		historyStyle.Width(width - historyStyle.GetHorizontalBorderSize()).Render(m.history.View()),
	}
	for _, line := range m.statusLines() {
		main = append(main, " "+bold.Foreground(red).Render(line))
	}
	main = append(main, " "+m.input.View(), m.footer(width))
	return lipgloss.JoinHorizontal(lipgloss.Top, sidebar, lipgloss.JoinVertical(lipgloss.Left, main...))
}

func (m *model) footer(width int) string {
	keys := []struct{ key, action string }{
		{"Ctrl+Q", "Sair"}, {"Esc", "Input"}, {"Alt+↑↓", "Sala"}, {"Ctrl+F", "Pesquisar"}, {"PgUp/PgDn", "Histórico"},
	}
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = bold.Render(k.key) + " " + dim.Render(k.action)
	}
	return ansi.Truncate(" "+strings.Join(parts, "  "), width, "…")
}
