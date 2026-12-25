// Package tui implements the interactive chat interface.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
	"github.com/Erasmo-Veloso/telchat/internal/client/ws"
)

const historyLimit = 50

// Run shows the interface until the user quits. If room is not empty, that room
// is opened first. The returned message, if any, explains why the interface
// closed by itself.
func Run(ctx context.Context, client *api.Client, room string) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var program *tea.Program
	listen := func(roomID string) {
		go ws.Listen(ctx, client, roomID, func(event any) { program.Send(event) })
	}
	program = tea.NewProgram(newModel(ctx, client, room, listen),
		tea.WithContext(ctx), tea.WithAltScreen(), tea.WithMouseCellMotion())

	final, err := program.Run()
	if err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		return "", err
	}
	if m, ok := final.(model); ok {
		return m.exitMessage, nil
	}
	return "", nil
}

type model struct {
	ctx    context.Context
	client *api.Client
	listen func(roomID string) // starts receiving the events of a room

	state
	startRoom string // from the command line

	input     textinput.Model
	search    textinput.Model
	searching bool
	history   viewport.Model
	sending   bool

	status   string
	statusID int // identifies the latest status, so that only it is cleared

	width, height int
	exitMessage   string
}

func newModel(ctx context.Context, client *api.Client, room string, listen func(string)) model {
	input := textinput.New()
	input.Placeholder = "Escreva alguma coisa"
	input.Prompt = "> "
	input.Focus()

	search := textinput.New()
	search.Placeholder = "Pesquisar sala…"
	search.Prompt = "/ "

	history := viewport.New(0, 0)
	history.KeyMap = viewport.KeyMap{} // keys are handled by model.key

	return model{
		ctx: ctx, client: client, listen: listen, startRoom: room,
		state: newState(), input: input, search: search, history: history,
	}
}

// Messages with the results of requests.
type (
	profileLoaded struct {
		me  api.User
		err error
	}
	historyLoaded struct {
		roomID   string
		messages []api.Message
		err      error
	}
	messageSent struct {
		message api.Message
		err     error
	}
	statusExpired struct{ id int }
)

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, func() tea.Msg {
		me, err := m.client.Me(m.ctx)
		return profileLoaded{me, err}
	})
}

func (m model) loadHistory(roomID string) tea.Cmd {
	return func() tea.Msg {
		messages, err := m.client.Messages(m.ctx, roomID, api.MessageQuery{Limit: historyLimit})
		return historyLoaded{roomID, messages, err}
	}
}

func (m model) send(roomID, content string) tea.Cmd {
	return func() tea.Msg {
		message, err := m.client.SendMessage(m.ctx, roomID, content)
		return messageSent{message, err}
	}
}

func bell() tea.Msg {
	os.Stdout.WriteString("\a")
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil

	case tea.KeyMsg:
		return m.key(msg)

	case tea.MouseMsg:
		return m.mouse(msg)

	case profileLoaded:
		return m.profileLoaded(msg)

	case historyLoaded:
		if msg.err != nil {
			return m.failed("Erro ao buscar mensagens", msg.err)
		}
		m.loaded(msg.roomID, msg.messages)
		m.refreshHistory()
		return m, nil

	case messageSent:
		m.sending = false
		if msg.err != nil {
			return m.failed("Falha ao enviar (mensagem mantida no campo)", msg.err)
		}
		m.input.Reset()
		m.setStatus("")
		m.add(msg.message)
		m.refreshHistory()
		return m, nil

	case ws.Status:
		m.online[msg.RoomID] = msg.Connected
		return m, nil

	case ws.Event:
		return m.event(msg)

	case statusExpired:
		if msg.id == m.statusID {
			m.setStatus("")
		}
		return m, nil
	}

	// Anything else is for the inputs, such as cursor blinks.
	var inputCmd, searchCmd tea.Cmd
	m.input, inputCmd = m.input.Update(msg)
	m.search, searchCmd = m.search.Update(msg)
	return m, tea.Batch(inputCmd, searchCmd)
}

func (m model) profileLoaded(msg profileLoaded) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.failed("Erro ao carregar perfil", msg.err)
	}
	m.setUser(msg.me)
	for _, r := range m.rooms {
		m.listen(r.ID)
	}
	if len(m.rooms) == 0 {
		return m, m.flash("Ainda não estás em nenhuma sala. Cria uma com: telchat room create NOME", 0)
	}

	start := m.rooms[0].ID
	var warning tea.Cmd
	if m.startRoom != "" {
		if id, ok := m.findRoom(m.startRoom); ok {
			start = id
		} else {
			warning = m.flash(fmt.Sprintf("Sala '%s' não encontrada — abrindo sala padrão.", api.PrintableLine(m.startRoom)), 5*time.Second)
		}
	}
	m, cmd := m.open(start)
	return m, tea.Batch(warning, cmd)
}

func (m model) event(e ws.Event) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch e.Kind {
	case ws.Created:
		if m.add(e.Message) && e.RoomID != m.active && e.UserID != m.me.ID {
			cmd = bell
		}
	case ws.Updated:
		m.edit(e.RoomID, e.ID, e.Content)
	case ws.Deleted:
		m.remove(e.RoomID, e.ID)
	}
	if e.RoomID == m.active {
		m.refreshHistory()
	}
	return m, cmd
}

// open switches to a room and loads its messages.
func (m model) open(roomID string) (model, tea.Cmd) {
	if roomID == "" {
		return m, nil
	}
	m.setActive(roomID)
	m.stopSearch()
	m.refreshHistory()
	return m, m.loadHistory(roomID)
}

// failed shows an error. If the session is over, it closes the interface.
func (m model) failed(what string, err error) (tea.Model, tea.Cmd) {
	var auth *api.AuthError
	if errors.As(err, &auth) {
		m.exitMessage = "Sessão expirada. Faz login novamente: telchat login -e EMAIL"
		if err := m.client.Forget(); err != nil {
			m.exitMessage += "\n" + err.Error()
		}
		return m, tea.Quit
	}
	return m, m.flash(fmt.Sprintf("⚠ %s: %s", what, api.PrintableLine(err.Error())), 8*time.Second)
}

func (m *model) setStatus(text string) {
	m.status = text
	m.statusID++
	m.layout()
}

// flash shows a status for some time, or until the next one if it is zero.
func (m *model) flash(text string, d time.Duration) tea.Cmd {
	m.setStatus(text)
	if d == 0 {
		return nil
	}
	id := m.statusID
	return tea.Tick(d, func(time.Time) tea.Msg { return statusExpired{id} })
}

func (m *model) startSearch() {
	m.searching = true
	m.search.Reset()
	m.search.Focus()
	m.input.Blur()
}

func (m *model) stopSearch() {
	m.searching = false
	m.search.Reset()
	m.search.Blur()
	m.input.Focus()
}

func (m model) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+q", "ctrl+c":
		return m, tea.Quit
	case "ctrl+f":
		m.startSearch()
		return m, textinput.Blink
	case "esc":
		m.stopSearch()
		return m, textinput.Blink
	case "alt+up":
		return m.open(m.neighbour(-1))
	case "alt+down":
		return m.open(m.neighbour(1))
	case "pgup":
		m.history.HalfPageUp()
		return m, nil
	case "pgdown":
		m.history.HalfPageDown()
		return m, nil
	case "enter":
		if m.searching {
			if rooms := m.matchingRooms(m.search.Value()); len(rooms) > 0 {
				return m.open(rooms[0].ID)
			}
			return m, nil
		}
		content := strings.TrimSpace(m.input.Value())
		if content == "" || m.active == "" || m.sending {
			return m, nil
		}
		m.sending = true
		return m, m.send(m.active, content)
	}

	var cmd tea.Cmd
	if m.searching {
		m.search, cmd = m.search.Update(msg)
	} else if !m.sending { // the input is cleared once the message is sent
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

func (m model) mouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && msg.X < sidebarWidth {
		if rows := m.sidebarRows(); msg.Y < len(rows) && rows[msg.Y].roomID != "" {
			return m.open(rows[msg.Y].roomID)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.history, cmd = m.history.Update(msg) // scroll wheel
	return m, cmd
}
