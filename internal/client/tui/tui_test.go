package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
	"github.com/Erasmo-Veloso/telchat/internal/client/ws"
)

// newTestModel returns a model in the room "geral". Its commands are not run.
func newTestModel(t *testing.T) model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir()))
	store, err := api.DefaultTokenStore()
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(t.Context(), api.New("http://127.0.0.1:1", store), "geral", func(string) {})
	return update(m,
		tea.WindowSizeMsg{Width: 100, Height: 30},
		profileLoaded{me: api.User{ID: "me", Username: "ana", Rooms: []api.Room{
			{ID: "s", Name: "segredos", Type: "private"},
			{ID: "g", Name: "geral", Type: "public"},
			{ID: "b", Name: "backend", Type: "public"},
		}}},
	)
}

func update(m model, msgs ...tea.Msg) model {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(model)
	}
	return m
}

func created(room, id, user, content string) ws.Event {
	return ws.Event{Message: api.Message{ID: id, RoomID: room, UserID: user, Username: user, Content: content, CreatedAt: "2026-01-01T10:00:0" + id + "Z"}}
}

func press(keys ...string) (msgs []tea.Msg) {
	types := map[string]tea.KeyMsg{
		"alt+down": {Type: tea.KeyDown, Alt: true}, "alt+up": {Type: tea.KeyUp, Alt: true},
		"ctrl+f": {Type: tea.KeyCtrlF}, "enter": {Type: tea.KeyEnter}, "esc": {Type: tea.KeyEsc},
	}
	for _, k := range keys {
		msg, ok := types[k]
		if !ok {
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func contents(m model, room string) string {
	var out []string
	for _, msg := range m.messages[room] {
		out = append(out, msg.Content)
	}
	return strings.Join(out, " ")
}

func TestEvents(t *testing.T) {
	m := newTestModel(t)
	m = update(m, created("g", "1", "bob", "um"), created("g", "1", "bob", "um"), created("b", "2", "bob", "dois"))
	if got := contents(m, "g"); got != "um" {
		t.Errorf("duplicate event: %q", got)
	}
	if !m.unread["b"] || m.unread["g"] {
		t.Errorf("unread: %v", m.unread)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "um") || !strings.Contains(view, "backend •") {
		t.Errorf("view:\n%s", view)
	}

	edited := created("g", "1", "", "novo")
	edited.Kind = ws.Updated
	m = update(m, edited)
	if got := contents(m, "g"); got != "novo" {
		t.Errorf("after edit: %q", got)
	}
	edited.Kind = ws.Deleted
	m = update(m, edited)
	if got := contents(m, "g"); got != "" {
		t.Errorf("after deletion: %q", got)
	}
}

func TestHistoryKeepsNewerMessages(t *testing.T) {
	m := newTestModel(t)
	m = update(m, created("g", "3", "bob", "três"), historyLoaded{roomID: "g", messages: []api.Message{
		created("g", "1", "bob", "um").Message, created("g", "2", "bob", "dois").Message,
	}})
	if got := contents(m, "g"); got != "um dois três" {
		t.Errorf("got %q", got)
	}
}

func TestSwitchRooms(t *testing.T) {
	m := newTestModel(t)
	for _, step := range []struct {
		keys []string
		want string
	}{
		{nil, "g"}, // chosen on the command line
		{[]string{"alt+down"}, "b"},
		{[]string{"alt+down"}, "s"}, // private rooms come after public ones
		{[]string{"alt+down"}, "g"},
		{[]string{"alt+up"}, "s"},
		{[]string{"ctrl+f", "BACK", "enter"}, "b"},
		{[]string{"ctrl+f", "nada", "enter", "esc"}, "b"},
	} {
		if m = update(m, press(step.keys...)...); m.active != step.want {
			t.Errorf("%v: in room %s, want %s", step.keys, m.active, step.want)
		}
	}

	for y, row := range m.sidebarRows() {
		if row.roomID == "g" {
			m = update(m, tea.MouseMsg{X: 3, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		}
	}
	if m.active != "g" {
		t.Errorf("click: in room %s", m.active)
	}
}

func TestSend(t *testing.T) {
	m := update(newTestModel(t), press("olá", "enter", "x")...)
	if !m.sending || m.input.Value() != "olá" {
		t.Errorf("while sending: %v, %q", m.sending, m.input.Value())
	}
	failed := update(m, messageSent{err: &api.StatusError{Status: 413, Detail: "Message too large"}})
	if failed.input.Value() != "olá" || !strings.Contains(failed.status, "Message too large") {
		t.Errorf("after failure: %q, %q", failed.input.Value(), failed.status)
	}
	// The response and the event may come in any order.
	event := created("g", "1", "me", "olá")
	m = update(m, event, messageSent{message: event.Message})
	if m.input.Value() != "" || contents(m, "g") != "olá" {
		t.Errorf("after success: %q, %q", m.input.Value(), contents(m, "g"))
	}
}

func TestSessionExpired(t *testing.T) {
	m, cmd := newTestModel(t).Update(historyLoaded{err: &api.AuthError{}})
	if m.(model).exitMessage == "" || cmd == nil {
		t.Error("the interface did not close")
	}
}

func TestViewFitsWindow(t *testing.T) {
	m := newTestModel(t)
	m = update(m, created("g", "1", "bob", strings.Repeat("palavra ", 50)+"\x1b[2J"))
	m.setStatus(strings.Repeat("erro ", 100))
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 30}, {Width: 60, Height: 14}} {
		view := update(m, size).View()
		if strings.Contains(view, "\x1b[2J") {
			t.Error("escape sequence from a message reached the terminal")
		}
		lines := strings.Split(view, "\n")
		if len(lines) > size.Height {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, line := range lines {
			if w := ansi.StringWidth(line); w > size.Width {
				t.Errorf("%v: line is %d wide: %q", size, w, ansi.Strip(line))
			}
		}
	}
}
