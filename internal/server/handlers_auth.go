package server

import (
	"errors"
	"net"
	"net/http"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

// issueTokens starts a session for a user and writes its tokens.
func (s *Server) issueTokens(w http.ResponseWriter, r *http.Request, status int, userID string) error {
	access, err := s.cfg.newAccessToken(userID)
	if err != nil {
		return err
	}
	refresh := newRefreshToken()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	err = s.store.createRefreshToken(r.Context(), refreshToken{
		UserID:    userID,
		TokenHash: hashToken(refresh),
		IP:        ip,
		UserAgent: truncate(r.UserAgent(), 512),
		ExpiresAt: now().Add(s.cfg.RefreshTokenTTL),
	})
	if err != nil {
		return err
	}
	return writeJSON(w, status, tokenResponse{access, refresh, "bearer"})
}

// truncate shortens s to at most n characters.
func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	in, err := readBody(w, r)
	if err != nil {
		return err
	}
	username, email, password := in.username("username"), in.email("email"), in.password("password")
	if err := in.err(); err != nil {
		return err
	}

	taken := httpError{http.StatusConflict, "Username or email already taken"}
	usernameTaken, emailTaken, err := s.store.userTaken(r.Context(), username, email, "")
	if err != nil {
		return err
	}
	if usernameTaken || emailTaken {
		return taken
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	u, err := s.store.createUser(r.Context(), username, email, hash)
	if errors.Is(err, errConflict) { // lost a race with another registration
		return taken
	}
	if err != nil {
		return err
	}
	return s.issueTokens(w, r, http.StatusCreated, u.ID)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	in, err := readBody(w, r)
	if err != nil {
		return err
	}
	email := in.email("email")
	password, _ := in.text("password")
	if err := in.err(); err != nil {
		return err
	}

	u, err := s.store.userByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, errNotFound) {
		return err
	}
	if err != nil || !verifyPassword(password, u.PasswordHash) {
		return httpError{http.StatusUnauthorized, "Invalid credentials"}
	}
	return s.issueTokens(w, r, http.StatusOK, u.ID)
}

// refresh exchanges a refresh token for a new pair of tokens.
func (s *Server) refresh(w http.ResponseWriter, r *http.Request) error {
	in, err := readBody(w, r)
	if err != nil {
		return err
	}
	token, _ := in.text("refresh_token")
	if err := in.err(); err != nil {
		return err
	}
	userID, err := s.store.useRefreshToken(r.Context(), hashToken(token))
	if err != nil {
		return orHTTP(err, errNotFound, http.StatusUnauthorized, "Invalid or expired refresh token")
	}
	return s.issueTokens(w, r, http.StatusOK, userID)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ user) error {
	in, err := readBody(w, r)
	if err != nil {
		return err
	}
	token, _ := in.text("refresh_token")
	if err := in.err(); err != nil {
		return err
	}
	if err := s.store.revokeRefreshToken(r.Context(), hashToken(token)); err != nil && !errors.Is(err, errNotFound) {
		return err
	}
	return noContent(w)
}

type meRoomResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Role      string    `json:"role"`
	JoinedAt  timestamp `json:"joined_at"`
	CreatedAt timestamp `json:"created_at"`
}

type meResponse struct {
	userResponse
	Rooms []meRoomResponse `json:"rooms"`
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u user) error {
	rooms, err := s.store.joinedRooms(r.Context(), u.ID)
	if err != nil {
		return err
	}
	resp := meResponse{newUserResponse(u), make([]meRoomResponse, len(rooms))}
	for i, rm := range rooms {
		resp.Rooms[i] = meRoomResponse{rm.ID, rm.Name, rm.Type, rm.Role, timestamp(rm.JoinedAt), timestamp(rm.CreatedAt)}
	}
	return writeJSON(w, http.StatusOK, resp)
}
