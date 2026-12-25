// Package api is a client for the telchat REST API.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultServer  = "http://localhost:8000"
	requestTimeout = 10 * time.Second
	maxResponse    = 32 << 20
)

// ServerURL returns the server chosen by the user with CHAT_SERVER_URL.
func ServerURL() string {
	if s := os.Getenv("CHAT_SERVER_URL"); s != "" {
		return strings.TrimRight(s, "/")
	}
	return defaultServer
}

// Room is a chat room. Role and JoinedAt are only set in User.Rooms.
type Room struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`
	Role      string `json:"role"`
	JoinedAt  string `json:"joined_at"`
}

// User is a user profile. Search results only have ID, Username and Status.
type User struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	IsAdmin   bool   `json:"is_admin"`
	Rooms     []Room `json:"rooms"`
}

// Member is a member of a room.
type Member struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	JoinedAt string `json:"joined_at"`
}

// Message is a chat message.
type Message struct {
	ID        string `json:"id"`
	RoomID    string `json:"room_id"`
	UserID    string `json:"user_id"`
	Username  string `json:"username"`
	Content   string `json:"content"`
	CreatedAt string `json:"created_at"`
}

// Sender returns the name to show as the author of the message.
func (m Message) Sender() string {
	switch {
	case m.Username != "":
		return m.Username
	case m.UserID != "":
		return ShortID(m.UserID)
	}
	return "???"
}

// ShortID returns the first characters of a UUID, enough to tell a few apart.
func ShortID(id string) string { return id[:min(len(id), 8)] }

// Client calls the API on behalf of a user. When the access token expires it
// gets a new one and saves it. It is safe for concurrent use.
type Client struct {
	server string
	http   *http.Client
	store  TokenStore

	mu     sync.Mutex // held while refreshing
	tokens Tokens
}

// New returns a client with the session saved in store, if there is one.
func New(server string, store TokenStore) *Client {
	return &Client{
		server: strings.TrimRight(server, "/"),
		http:   &http.Client{Timeout: requestTimeout},
		store:  store,
		tokens: store.Load(),
	}
}

func (c *Client) currentTokens() Tokens {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tokens
}

// LoggedIn reports whether the client has a session, which may have expired.
func (c *Client) LoggedIn() bool { return c.currentTokens().Access != "" }

func (c *Client) setTokens(t Tokens) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens = t
	return c.store.Save(t)
}

// Forget deletes the session from this machine.
func (c *Client) Forget() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens = Tokens{}
	return c.store.Clear()
}

// SocketURL returns the WebSocket address of a room, which includes the token.
func (c *Client) SocketURL(roomID string) string {
	base := c.server
	if rest, ok := strings.CutPrefix(base, "http"); ok { // http→ws, https→wss
		base = "ws" + rest
	}
	return fmt.Sprintf("%s/ws/rooms/%s?token=%s", base, url.PathEscape(roomID), url.QueryEscape(c.currentTokens().Access))
}

// call makes an authenticated request, refreshing the session if needed.
func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	access := c.currentTokens().Access
	err := c.send(ctx, access, method, path, body, out)

	var auth *AuthError
	if !errors.As(err, &auth) || auth.Detail == wrongPassword {
		return err
	}
	access, refreshErr := c.refresh(ctx, access)
	if refreshErr != nil {
		return refreshErr
	}
	return c.send(ctx, access, method, path, body, out)
}

// fetch is call for requests that return a T.
func fetch[T any](ctx context.Context, c *Client, method, path string, body any) (T, error) {
	var v T
	err := c.call(ctx, method, path, body, &v)
	return v, err
}

// refresh replaces the expired access token and returns the new one.
func (c *Client) refresh(ctx context.Context, expired string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tokens.Access != expired {
		return c.tokens.Access, nil // another request has just refreshed it
	}
	// Another process may have done it too. Refresh tokens only work once.
	if saved := c.store.Load(); saved.Access != "" && saved.Access != expired {
		c.tokens = saved
		return saved.Access, nil
	}
	if c.tokens.Refresh == "" {
		return "", &AuthError{"no refresh token"}
	}
	var t Tokens
	err := c.send(ctx, "", http.MethodPost, "/auth/refresh", map[string]string{"refresh_token": c.tokens.Refresh}, &t)
	if err != nil {
		return "", err
	}
	c.tokens = t
	return t.Access, c.store.Save(t)
}

func (c *Client) send(ctx context.Context, access, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.server+"/api/v1"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return &NetworkError{err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return &NetworkError{err}
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return &AuthError{errorDetail(data)}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return &StatusError{resp.StatusCode, errorDetail(data)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("resposta inválida do servidor: %w", err)
	}
	return nil
}

// ── session ──────────────────────────────────────────────────────────

// Login starts a session.
func (c *Client) Login(ctx context.Context, email, password string) error {
	return c.start(ctx, "/auth/login", map[string]string{"email": email, "password": password})
}

// Register creates an account and starts a session.
func (c *Client) Register(ctx context.Context, username, email, password string) error {
	return c.start(ctx, "/auth/register", map[string]string{"username": username, "email": email, "password": password})
}

func (c *Client) start(ctx context.Context, path string, credentials map[string]string) error {
	var t Tokens
	if err := c.send(ctx, "", http.MethodPost, path, credentials, &t); err != nil {
		return err
	}
	return c.setTokens(t)
}

// Logout ends the session on the server and on this machine.
func (c *Client) Logout(ctx context.Context) error {
	// Check the session first: an expired one is refreshed, which replaces the
	// refresh token that has to be revoked.
	if _, err := c.Me(ctx); err != nil {
		return err
	}
	if refresh := c.currentTokens().Refresh; refresh != "" {
		if err := c.call(ctx, http.MethodPost, "/auth/logout", map[string]string{"refresh_token": refresh}, nil); err != nil {
			return err
		}
	}
	return c.Forget()
}

// ── users ────────────────────────────────────────────────────────────

// Me returns the user's own profile, with their rooms.
func (c *Client) Me(ctx context.Context) (User, error) {
	return fetch[User](ctx, c, http.MethodGet, "/auth/me", nil)
}

// SearchUsers returns the active users whose name contains query.
func (c *Client) SearchUsers(ctx context.Context, query string) ([]User, error) {
	return fetch[[]User](ctx, c, http.MethodGet, "/users?"+url.Values{"search": {query}}.Encode(), nil)
}

// UpdateProfile changes the user's name, email or both. Empty values are kept.
func (c *Client) UpdateProfile(ctx context.Context, username, email string) (User, error) {
	body := map[string]string{}
	if username != "" {
		body["username"] = username
	}
	if email != "" {
		body["email"] = email
	}
	return fetch[User](ctx, c, http.MethodPatch, "/users/me", body)
}

// wrongPassword is the detail of the 401 response that is not about the session.
const wrongPassword = "Invalid current password"

// ErrWrongPassword is returned by ChangePassword.
var ErrWrongPassword = errors.New("a senha atual está incorreta")

// ChangePassword changes the user's own password.
func (c *Client) ChangePassword(ctx context.Context, current, password string) error {
	err := c.call(ctx, http.MethodPatch, "/users/me/password",
		map[string]string{"current_password": current, "new_password": password}, nil)
	var auth *AuthError
	if errors.As(err, &auth) && auth.Detail == wrongPassword {
		return ErrWrongPassword
	}
	return err
}

// AllUsers returns every user. Only for admins.
func (c *Client) AllUsers(ctx context.Context) ([]User, error) {
	return fetch[[]User](ctx, c, http.MethodGet, "/users/admin/all", nil)
}

// SetUserActive activates or deactivates a user. Only for admins.
func (c *Client) SetUserActive(ctx context.Context, userID string, active bool) error {
	action := "deactivate"
	if active {
		action = "activate"
	}
	return c.call(ctx, http.MethodPatch, "/users/"+url.PathEscape(userID)+"/"+action, nil, nil)
}

// ── rooms ────────────────────────────────────────────────────────────

func roomPath(roomID string) string { return "/rooms/" + url.PathEscape(roomID) }

func memberPath(roomID, userID string) string {
	return roomPath(roomID) + "/members/" + url.PathEscape(userID)
}

// Rooms returns the rooms the user is in whose name contains search.
func (c *Client) Rooms(ctx context.Context, search string) ([]Room, error) {
	path := "/rooms"
	if search != "" {
		path += "?" + url.Values{"search": {search}}.Encode()
	}
	return fetch[[]Room](ctx, c, http.MethodGet, path, nil)
}

// Room returns a room the user is in.
func (c *Client) Room(ctx context.Context, roomID string) (Room, error) {
	return fetch[Room](ctx, c, http.MethodGet, roomPath(roomID), nil)
}

// CreateRoom creates a room of type "public", "private" or "dm".
func (c *Client) CreateRoom(ctx context.Context, name, roomType string) (Room, error) {
	return fetch[Room](ctx, c, http.MethodPost, "/rooms", map[string]string{"name": name, "type": roomType})
}

// DeleteRoom deletes a room the user owns.
func (c *Client) DeleteRoom(ctx context.Context, roomID string) error {
	return c.call(ctx, http.MethodDelete, roomPath(roomID), nil, nil)
}

// Members returns the members of a room.
func (c *Client) Members(ctx context.Context, roomID string) ([]Member, error) {
	return fetch[[]Member](ctx, c, http.MethodGet, roomPath(roomID)+"/members", nil)
}

// AddMember adds a user to a room.
func (c *Client) AddMember(ctx context.Context, roomID, userID string) error {
	return c.call(ctx, http.MethodPost, memberPath(roomID, userID), nil, nil)
}

// RemoveMember removes a user, possibly the caller, from a room.
func (c *Client) RemoveMember(ctx context.Context, roomID, userID string) error {
	return c.call(ctx, http.MethodDelete, memberPath(roomID, userID), nil, nil)
}

// Ban bans a user from a room.
func (c *Client) Ban(ctx context.Context, roomID, userID string) error {
	return c.call(ctx, http.MethodPost, memberPath(roomID, userID)+"/ban", nil, nil)
}

// Unban lifts a ban.
func (c *Client) Unban(ctx context.Context, roomID, userID string) error {
	return c.call(ctx, http.MethodDelete, memberPath(roomID, userID)+"/ban", nil, nil)
}

// ── messages ─────────────────────────────────────────────────────────

// MessageQuery selects messages of a room.
type MessageQuery struct {
	Search string // only messages containing this text
	Before string // only messages older than the one with this id
	Limit  int
}

// Messages returns messages of a room, oldest first.
func (c *Client) Messages(ctx context.Context, roomID string, q MessageQuery) ([]Message, error) {
	values := url.Values{"limit": {strconv.Itoa(q.Limit)}}
	if q.Search != "" {
		values.Set("search", q.Search)
	}
	if q.Before != "" {
		values.Set("before", q.Before)
	}
	return fetch[[]Message](ctx, c, http.MethodGet, roomPath(roomID)+"/messages?"+values.Encode(), nil)
}

func messagePath(roomID, messageID string) string {
	return roomPath(roomID) + "/messages/" + url.PathEscape(messageID)
}

// SendMessage posts a message to a room.
func (c *Client) SendMessage(ctx context.Context, roomID, content string) (Message, error) {
	return fetch[Message](ctx, c, http.MethodPost, roomPath(roomID)+"/messages", map[string]string{"content": content})
}

// EditMessage replaces the content of one of the user's messages.
func (c *Client) EditMessage(ctx context.Context, roomID, messageID, content string) error {
	return c.call(ctx, http.MethodPatch, messagePath(roomID, messageID), map[string]string{"content": content}, nil)
}

// DeleteMessage deletes a message.
func (c *Client) DeleteMessage(ctx context.Context, roomID, messageID string) error {
	return c.call(ctx, http.MethodDelete, messagePath(roomID, messageID), nil, nil)
}
