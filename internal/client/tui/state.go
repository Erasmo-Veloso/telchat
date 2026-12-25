package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/Erasmo-Veloso/telchat/internal/client/api"
)

// roomGroups are the sections of the sidebar, in order.
var roomGroups = []struct{ roomType, label, icon string }{
	{"public", "Salas Públicas", "#"},
	{"private", "Salas Privadas", "🔒"},
	{"dm", "Mensagens Diretas", "@"},
}

func groupIndex(roomType string) int {
	for i, g := range roomGroups {
		if g.roomType == roomType {
			return i
		}
	}
	return 0
}

// state is what the client knows about the user's rooms.
type state struct {
	me       api.User
	rooms    []api.Room // in the order of the sidebar
	active   string     // room id
	messages map[string][]api.Message
	unread   map[string]bool
	online   map[string]bool // rooms with a live connection
}

func newState() state {
	return state{
		messages: map[string][]api.Message{},
		unread:   map[string]bool{},
		online:   map[string]bool{},
	}
}

func (s *state) setUser(me api.User) {
	s.me = me
	s.rooms = slices.Clone(me.Rooms)
	slices.SortStableFunc(s.rooms, func(a, b api.Room) int { return groupIndex(a.Type) - groupIndex(b.Type) })
}

// findRoom returns the id of the room with the given name or id.
func (s *state) findRoom(name string) (string, bool) {
	for _, r := range s.rooms {
		if r.Name == name || r.ID == name {
			return r.ID, true
		}
	}
	return "", false
}

// matchingRooms returns the rooms whose name contains filter.
func (s *state) matchingRooms(filter string) []api.Room {
	filter = strings.ToLower(strings.TrimSpace(filter))
	var out []api.Room
	for _, r := range s.rooms {
		if strings.Contains(strings.ToLower(r.Name), filter) {
			out = append(out, r)
		}
	}
	return out
}

func (s *state) roomName(id string) string {
	for _, r := range s.rooms {
		if r.ID == id {
			return api.PrintableLine(r.Name)
		}
	}
	return "-"
}

// neighbour returns the room offset positions after the active one.
func (s *state) neighbour(offset int) string {
	if len(s.rooms) == 0 {
		return ""
	}
	i := max(slices.IndexFunc(s.rooms, func(r api.Room) bool { return r.ID == s.active }), 0)
	n := len(s.rooms)
	return s.rooms[((i+offset)%n+n)%n].ID
}

func (s *state) setActive(roomID string) {
	s.active = roomID
	delete(s.unread, roomID)
}

// connected reports whether every room has a live connection.
func (s *state) connected() bool {
	for _, r := range s.rooms {
		if !s.online[r.ID] {
			return false
		}
	}
	return len(s.rooms) > 0
}

// loaded stores the messages fetched for a room. Messages that are already there
// and are newer than all of them are kept: they arrived in the meantime.
func (s *state) loaded(roomID string, fetched []api.Message) {
	var last time.Time
	if len(fetched) > 0 {
		last = parseTime(fetched[len(fetched)-1].CreatedAt)
	}
	merged := slices.Clone(fetched)
	for _, m := range s.messages[roomID] {
		if parseTime(m.CreatedAt).After(last) && !contains(fetched, m.ID) {
			merged = append(merged, m)
		}
	}
	s.messages[roomID] = merged
}

// add appends a message and reports whether it was new. A message sent from here
// arrives twice: in the response and as an event.
func (s *state) add(m api.Message) bool {
	if contains(s.messages[m.RoomID], m.ID) {
		return false
	}
	s.messages[m.RoomID] = append(s.messages[m.RoomID], m)
	if m.RoomID != s.active {
		s.unread[m.RoomID] = true
	}
	return true
}

func (s *state) edit(roomID, messageID, content string) {
	for i, m := range s.messages[roomID] {
		if m.ID == messageID {
			s.messages[roomID][i].Content = content
		}
	}
}

func (s *state) remove(roomID, messageID string) {
	s.messages[roomID] = slices.DeleteFunc(s.messages[roomID], func(m api.Message) bool { return m.ID == messageID })
}

func contains(messages []api.Message, id string) bool {
	return slices.ContainsFunc(messages, func(m api.Message) bool { return m.ID == id })
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
