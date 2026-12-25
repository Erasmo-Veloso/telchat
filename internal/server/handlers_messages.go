package server

import (
	"encoding/json"
	"net/http"
	"strings"
)

type messageResponse struct {
	ID        string    `json:"id"`
	RoomID    string    `json:"room_id"`
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Content   string    `json:"content"`
	CreatedAt timestamp `json:"created_at"`
}

func newMessageResponse(m message) messageResponse {
	return messageResponse{m.ID, m.RoomID, m.UserID, m.Username, m.Content, timestamp(m.CreatedAt)}
}

// Events sent to the WebSocket clients of a room. New messages have no type.
type (
	messageCreatedEvent struct {
		ID        string `json:"id"`
		RoomID    string `json:"room_id"`
		UserID    string `json:"user_id"`
		Username  string `json:"username"`
		Content   string `json:"content"`
		CreatedAt string `json:"created_at"`
	}
	messageUpdatedEvent struct {
		Type      string `json:"type"`
		ID        string `json:"id"`
		RoomID    string `json:"room_id"`
		Content   string `json:"content"`
		UpdatedAt string `json:"updated_at"`
	}
	messageDeletedEvent struct {
		Type   string `json:"type"`
		ID     string `json:"id"`
		RoomID string `json:"room_id"`
	}
)

func roomChannel(roomID string) string { return "room:" + roomID }

// broadcast sends an event to the members of a room who are connected. The
// change it describes is already saved, so failures are only logged.
func (s *Server) broadcast(r *http.Request, roomID string, event any) {
	payload, err := json.Marshal(event)
	if err == nil {
		err = s.redis.Publish(r.Context(), roomChannel(roomID), payload).Err()
	}
	if err != nil {
		s.log.Error("broadcast failed", "room_id", roomID, "err", err)
	}
}

// messageRoom is like roomFor, with the error used by the message endpoints.
func (s *Server) messageRoom(r *http.Request, u user) (joinedRoom, error) {
	id, err := pathID(r, "room_id")
	if err != nil {
		return joinedRoom{}, err
	}
	rm, err := s.store.joinedRoom(r.Context(), id, u.ID)
	return rm, orHTTP(err, errNotFound, http.StatusForbidden, "Not a member of this room")
}

// messageIn returns the message in the request path, which must be in roomID.
func (s *Server) messageIn(r *http.Request, roomID string) (message, error) {
	id, err := pathID(r, "message_id")
	if err != nil {
		return message{}, err
	}
	m, err := s.store.message(r.Context(), id)
	if err == nil && m.RoomID != roomID {
		return message{}, httpError{http.StatusNotFound, "Message not in this room"}
	}
	return m, orHTTP(err, errNotFound, http.StatusNotFound, "Message not found")
}

func (s *Server) checkSize(content string) error {
	if len(content) > s.cfg.MaxMessageSize {
		return httpError{http.StatusRequestEntityTooLarge, "Message too large"}
	}
	return nil
}

func (s *Server) listMessages(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.messageRoom(r, u)
	if err != nil {
		return err
	}
	in, q := readQuery(r)
	limit := in.limit(q, 50, 100)
	before := q.Get("before")
	if before != "" && !isUUID(before) {
		in.fail("uuid_parsing", "before", "Input should be a valid UUID", before, nil)
	}
	if err := in.err(); err != nil {
		return err
	}
	messages, err := s.store.messages(r.Context(), rm.ID, q.Get("search"), before, limit)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, mapSlice(messages, newMessageResponse))
}

// readContent reads the message content in the request body.
func readContent(w http.ResponseWriter, r *http.Request) (string, error) {
	in, err := readBody(w, r)
	if err != nil {
		return "", err
	}
	content, ok := in.text("content")
	if ok && strings.ContainsRune(content, 0) { // PostgreSQL cannot store NUL
		in.valueError("content", "Message must not contain NUL characters", content)
	}
	return content, in.err()
}

func (s *Server) postMessage(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.messageRoom(r, u)
	if err != nil {
		return err
	}
	content, err := readContent(w, r)
	if err != nil {
		return err
	}
	if err := s.checkSize(content); err != nil {
		return err
	}
	m, err := s.store.createMessage(r.Context(), rm.ID, u, content)
	if err != nil {
		return err
	}
	s.broadcast(r, rm.ID, messageCreatedEvent{m.ID, m.RoomID, m.UserID, m.Username, m.Content, formatTime(m.CreatedAt) + "+00:00"})
	return writeJSON(w, http.StatusCreated, newMessageResponse(m))
}

func (s *Server) updateMessage(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.messageRoom(r, u)
	if err != nil {
		return err
	}
	content, err := readContent(w, r)
	if err != nil {
		return err
	}
	m, err := s.messageIn(r, rm.ID)
	if err != nil {
		return err
	}
	if m.UserID != u.ID {
		return httpError{http.StatusForbidden, "Can only edit your own messages"}
	}
	if err := s.checkSize(content); err != nil {
		return err
	}
	if m, err = s.store.updateMessage(r.Context(), m, content); err != nil {
		return orHTTP(err, errNotFound, http.StatusNotFound, "Message not found")
	}
	s.broadcast(r, rm.ID, messageUpdatedEvent{"message_updated", m.ID, m.RoomID, m.Content, formatTime(m.UpdatedAt) + "+00:00"})
	return writeJSON(w, http.StatusOK, newMessageResponse(m))
}

// deleteMessage lets authors delete their messages, and managers any message.
func (s *Server) deleteMessage(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.messageRoom(r, u)
	if err != nil {
		return err
	}
	m, err := s.messageIn(r, rm.ID)
	if err != nil {
		return err
	}
	if m.UserID != u.ID && !canManage(rm.Role) {
		return errInsufficientPermissions
	}
	if err := s.store.deleteMessage(r.Context(), m.ID); err != nil {
		return orHTTP(err, errNotFound, http.StatusNotFound, "Message not found")
	}
	s.broadcast(r, rm.ID, messageDeletedEvent{"message_deleted", m.ID, m.RoomID})
	return noContent(w)
}
