package server

import (
	"errors"
	"net/http"
)

type userResponse struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Status    string    `json:"status"`
	CreatedAt timestamp `json:"created_at"`
}

func newUserResponse(u user) userResponse {
	return userResponse{u.ID, u.Username, u.Email, u.Status, timestamp(u.CreatedAt)}
}

// userSummary is what users can see of each other in search results.
type userSummary struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Status   string `json:"status"`
}

// mapSlice converts a slice. The result is never nil, so it encodes as [].
func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

func (s *Server) searchUsers(w http.ResponseWriter, r *http.Request, _ user) error {
	in, q := readQuery(r)
	search := q.Get("search")
	if !q.Has("search") {
		in.fail("missing", "search", "Field required", nil, nil)
	} else if search == "" {
		in.fail("string_too_short", "search", "String should have at least 1 character", "", map[string]any{"min_length": 1})
	}
	limit := in.limit(q, 20, 100)
	if err := in.err(); err != nil {
		return err
	}
	users, err := s.store.searchUsers(r.Context(), search, limit)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, mapSlice(users, func(u user) userSummary {
		return userSummary{u.ID, u.Username, u.Status}
	}))
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request, _ user) error {
	id, err := pathID(r, "user_id")
	if err != nil {
		return err
	}
	u, err := s.store.userByID(r.Context(), id)
	if err != nil {
		return orHTTP(err, errNotFound, http.StatusNotFound, "User not found")
	}
	return writeJSON(w, http.StatusOK, newUserResponse(u))
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request, u user) error {
	in, err := readBody(w, r)
	if err != nil {
		return err
	}
	username, email := u.Username, u.Email
	if in.has("username") {
		username = in.username("username")
	}
	if in.has("email") {
		email = in.email("email")
	}
	if err := in.err(); err != nil {
		return err
	}
	if username == u.Username && email == u.Email {
		return writeJSON(w, http.StatusOK, newUserResponse(u))
	}

	usernameTaken, emailTaken, err := s.store.userTaken(r.Context(), username, email, u.ID)
	switch {
	case err != nil:
		return err
	case usernameTaken:
		return httpError{http.StatusConflict, "Username already taken"}
	case emailTaken:
		return httpError{http.StatusConflict, "Email already taken"}
	}
	u, err = s.store.updateProfile(r.Context(), u.ID, username, email)
	if errors.Is(err, errConflict) { // lost a race with another user
		return httpError{http.StatusConflict, "Username or email already taken"}
	}
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, newUserResponse(u))
}

func (s *Server) updatePassword(w http.ResponseWriter, r *http.Request, u user) error {
	in, err := readBody(w, r)
	if err != nil {
		return err
	}
	current, _ := in.text("current_password")
	password := in.password("new_password")
	if err := in.err(); err != nil {
		return err
	}
	if !verifyPassword(current, u.PasswordHash) {
		return httpError{http.StatusUnauthorized, "Invalid current password"}
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	if err := s.store.updatePassword(r.Context(), u.ID, hash); err != nil {
		return err
	}
	return noContent(w)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ user) error {
	in, q := readQuery(r)
	limit := in.limit(q, 100, 1000)
	if err := in.err(); err != nil {
		return err
	}
	users, err := s.store.listUsers(r.Context(), limit)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, mapSlice(users, newUserResponse))
}

func (s *Server) setUserStatus(status string) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, _ user) error {
		id, err := pathID(r, "user_id")
		if err != nil {
			return err
		}
		if err := s.store.updateStatus(r.Context(), id, status); err != nil {
			return orHTTP(err, errNotFound, http.StatusNotFound, "User not found")
		}
		return noContent(w)
	}
}
