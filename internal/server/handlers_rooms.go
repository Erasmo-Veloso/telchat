package server

import (
	"net/http"
	"unicode/utf8"
)

const maxRoomName = 64

type roomResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	CreatedBy string    `json:"created_by"`
	CreatedAt timestamp `json:"created_at"`
}

func newRoomResponse(r room) roomResponse {
	return roomResponse{r.ID, r.Name, r.Type, r.CreatedBy, timestamp(r.CreatedAt)}
}

type memberResponse struct {
	UserID   string    `json:"user_id"`
	RoomID   string    `json:"room_id"`
	Role     string    `json:"role"`
	JoinedAt timestamp `json:"joined_at"`
}

func newMemberResponse(m member) memberResponse {
	return memberResponse{m.UserID, m.RoomID, m.Role, timestamp(m.JoinedAt)}
}

// canManage reports whether a role may manage members and messages.
func canManage(role string) bool { return role == roleOwner || role == roleAdmin }

var errInsufficientPermissions = httpError{http.StatusForbidden, "Insufficient permissions"}

// roomFor returns the room in the request path if u is a member of it.
func (s *Server) roomFor(r *http.Request, u user) (joinedRoom, error) {
	id, err := pathID(r, "room_id")
	if err != nil {
		return joinedRoom{}, err
	}
	rm, err := s.store.joinedRoom(r.Context(), id, u.ID)
	return rm, orHTTP(err, errNotFound, http.StatusForbidden, "Room not found or access denied")
}

// managedRoom is like roomFor but also requires u to be an owner or admin.
func (s *Server) managedRoom(r *http.Request, u user) (joinedRoom, error) {
	rm, err := s.roomFor(r, u)
	if err == nil && !canManage(rm.Role) {
		err = errInsufficientPermissions
	}
	return rm, err
}

func (s *Server) createRoom(w http.ResponseWriter, r *http.Request, u user) error {
	in, err := readBody(w, r)
	if err != nil {
		return err
	}
	name, ok := in.text("name")
	if ok && utf8.RuneCountInString(name) > maxRoomName {
		in.fail("string_too_long", "name", "String should have at most 64 characters", name, map[string]any{"max_length": maxRoomName})
	}
	roomType := in.oneOf("type", "public", "public", "private", "dm")
	if err := in.err(); err != nil {
		return err
	}
	rm, err := s.store.createRoom(r.Context(), name, roomType, u.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, newRoomResponse(rm))
}

func (s *Server) listRooms(w http.ResponseWriter, r *http.Request, u user) error {
	in, q := readQuery(r)
	limit := in.limit(q, 100, 1000)
	if err := in.err(); err != nil {
		return err
	}
	rooms, err := s.store.searchRooms(r.Context(), u.ID, q.Get("search"), limit)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, mapSlice(rooms, newRoomResponse))
}

func (s *Server) getRoom(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.roomFor(r, u)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newRoomResponse(rm.room))
}

func (s *Server) deleteRoom(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.roomFor(r, u)
	if err != nil {
		return err
	}
	if rm.Role != roleOwner {
		return httpError{http.StatusForbidden, "Only room owner can delete"}
	}
	if err := s.store.deleteRoom(r.Context(), rm.ID); err != nil {
		return err
	}
	return noContent(w)
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.roomFor(r, u)
	if err != nil {
		return err
	}
	members, err := s.store.members(r.Context(), rm.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, mapSlice(members, newMemberResponse))
}

// targetUser returns the id of the user in the request path, who must exist.
func (s *Server) targetUser(r *http.Request) (string, error) {
	id, err := pathID(r, "user_id")
	if err != nil {
		return "", err
	}
	_, err = s.store.userByID(r.Context(), id)
	return id, orHTTP(err, errNotFound, http.StatusNotFound, "User not found")
}

func (s *Server) addMember(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.managedRoom(r, u)
	if err != nil {
		return err
	}
	userID, err := s.targetUser(r)
	if err != nil {
		return err
	}
	m, err := s.store.addMember(r.Context(), rm.ID, userID)
	if err != nil {
		return orHTTP(err, errConflict, http.StatusConflict, "User already a member")
	}
	return writeJSON(w, http.StatusCreated, newMemberResponse(m))
}

// removeMember lets anyone leave a room, and managers remove others.
func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.roomFor(r, u)
	if err != nil {
		return err
	}
	userID, err := pathID(r, "user_id")
	if err != nil {
		return err
	}
	if userID != u.ID && !canManage(rm.Role) {
		return errInsufficientPermissions
	}
	if err := s.store.removeMember(r.Context(), rm.ID, userID); err != nil {
		return orHTTP(err, errNotFound, http.StatusNotFound, "Member not found")
	}
	return noContent(w)
}

func (s *Server) banMember(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.managedRoom(r, u)
	if err != nil {
		return err
	}
	userID, err := s.targetUser(r)
	if err != nil {
		return err
	}
	if err := s.store.ban(r.Context(), rm.ID, userID, u.ID); err != nil {
		return orHTTP(err, errConflict, http.StatusConflict, "User already banned from this room")
	}
	return noContent(w)
}

func (s *Server) unbanMember(w http.ResponseWriter, r *http.Request, u user) error {
	rm, err := s.managedRoom(r, u)
	if err != nil {
		return err
	}
	userID, err := pathID(r, "user_id")
	if err != nil {
		return err
	}
	if err := s.store.unban(r.Context(), rm.ID, userID); err != nil {
		return orHTTP(err, errNotFound, http.StatusNotFound, "User is not banned from this room")
	}
	return noContent(w)
}
