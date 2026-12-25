package server

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errNotFound = errors.New("not found")
	errConflict = errors.New("already exists")
)

const (
	roleOwner  = "owner"
	roleAdmin  = "admin"
	roleMember = "member"

	statusActive   = "active"
	statusInactive = "inactive"
)

type user struct {
	ID           string    `db:"id"`
	Username     string    `db:"username"`
	Email        string    `db:"email"`
	PasswordHash string    `db:"password_hash"`
	Status       string    `db:"status"`
	CreatedAt    time.Time `db:"created_at"`
}

type room struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	Type      string    `db:"type"`
	CreatedBy string    `db:"created_by"`
	CreatedAt time.Time `db:"created_at"`
}

type member struct {
	UserID   string    `db:"user_id"`
	RoomID   string    `db:"room_id"`
	Role     string    `db:"role"`
	JoinedAt time.Time `db:"joined_at"`
}

// joinedRoom is a room together with the membership of one user.
type joinedRoom struct {
	room
	Role     string    `db:"role"`
	JoinedAt time.Time `db:"joined_at"`
}

type message struct {
	ID        string    `db:"id"`
	RoomID    string    `db:"room_id"`
	UserID    string    `db:"user_id"`
	Username  string    `db:"username"`
	Content   string    `db:"content"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

const (
	userColumns    = `id, username, email, password_hash, status, created_at`
	roomColumns    = `r.id, r.name, r.type, r.created_by, r.created_at`
	memberColumns  = `user_id, room_id, role, joined_at`
	messageColumns = `m.id, m.room_id, m.user_id, u.username, m.content, m.created_at, m.updated_at`
)

type store struct {
	db *pgxpool.Pool
}

// now returns the current time with the precision PostgreSQL stores.
func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// one runs a query expected to return a single row.
func one[T any](ctx context.Context, s store, sql string, args ...any) (T, error) {
	rows, _ := s.db.Query(ctx, sql, args...) // the error is reported by CollectExactlyOneRow
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[T])
	return v, storeError(err)
}

// many runs a query returning any number of rows.
func many[T any](ctx context.Context, s store, sql string, args ...any) ([]T, error) {
	rows, _ := s.db.Query(ctx, sql, args...)
	return pgx.CollectRows(rows, pgx.RowToStructByName[T])
}

// exec runs a statement and returns errNotFound if it changed no rows.
func (s store) exec(ctx context.Context, sql string, args ...any) error {
	tag, err := s.db.Exec(ctx, sql, args...)
	if err != nil {
		return storeError(err)
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func storeError(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return errNotFound
	case errors.As(err, &pgErr) && pgErr.Code == "23505": // unique_violation
		return errConflict
	}
	return err
}

// ── users ────────────────────────────────────────────────────────────

func (s store) createUser(ctx context.Context, username, email, passwordHash string) (user, error) {
	return one[user](ctx, s, `
		INSERT INTO users (id, username, email, password_hash, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
		RETURNING `+userColumns,
		uuid.NewString(), username, email, passwordHash, statusActive, now())
}

func (s store) userByID(ctx context.Context, id string) (user, error) {
	return one[user](ctx, s, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
}

func (s store) userByEmail(ctx context.Context, email string) (user, error) {
	return one[user](ctx, s, `SELECT `+userColumns+` FROM users WHERE email = $1`, email)
}

// userTaken reports whether another user already has the username or email.
func (s store) userTaken(ctx context.Context, username, email, exceptID string) (usernameTaken, emailTaken bool, err error) {
	err = s.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE username = $1 AND id::text <> $3),
		       EXISTS (SELECT 1 FROM users WHERE email = $2 AND id::text <> $3)`,
		username, email, exceptID).Scan(&usernameTaken, &emailTaken)
	return usernameTaken, emailTaken, err
}

func (s store) searchUsers(ctx context.Context, search string, limit int) ([]user, error) {
	return many[user](ctx, s, `
		SELECT `+userColumns+` FROM users
		WHERE username ILIKE '%' || $1 || '%' AND status = $2
		ORDER BY username LIMIT $3`, search, statusActive, limit)
}

func (s store) listUsers(ctx context.Context, limit int) ([]user, error) {
	return many[user](ctx, s, `SELECT `+userColumns+` FROM users ORDER BY created_at DESC LIMIT $1`, limit)
}

func (s store) updateProfile(ctx context.Context, id, username, email string) (user, error) {
	return one[user](ctx, s, `
		UPDATE users SET username = $2, email = $3, updated_at = $4 WHERE id = $1
		RETURNING `+userColumns, id, username, email, now())
}

func (s store) updatePassword(ctx context.Context, id, passwordHash string) error {
	return s.exec(ctx, `UPDATE users SET password_hash = $2, updated_at = $3 WHERE id = $1`, id, passwordHash, now())
}

func (s store) updateStatus(ctx context.Context, id, status string) error {
	return s.exec(ctx, `UPDATE users SET status = $2, updated_at = $3 WHERE id = $1`, id, status, now())
}

// ── refresh tokens ───────────────────────────────────────────────────

type refreshToken struct {
	UserID    string
	TokenHash string
	IP        string
	UserAgent string
	ExpiresAt time.Time
}

func (s store) createRefreshToken(ctx context.Context, t refreshToken) error {
	return s.exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, ip_address, user_agent, expires_at, revoked, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6, false, $7)`,
		uuid.NewString(), t.UserID, t.TokenHash, t.IP, t.UserAgent, t.ExpiresAt, now())
}

// useRefreshToken revokes a valid token and returns the id of its user. It is a
// single statement so that a token cannot be redeemed twice.
func (s store) useRefreshToken(ctx context.Context, tokenHash string) (userID string, err error) {
	err = s.db.QueryRow(ctx, `
		UPDATE refresh_tokens SET revoked = true
		WHERE token_hash = $1 AND NOT revoked AND expires_at > $2
		RETURNING user_id`, tokenHash, now()).Scan(&userID)
	return userID, storeError(err)
}

func (s store) revokeRefreshToken(ctx context.Context, tokenHash string) error {
	return s.exec(ctx, `UPDATE refresh_tokens SET revoked = true WHERE token_hash = $1`, tokenHash)
}

// ── rooms ────────────────────────────────────────────────────────────

// createRoom creates a room owned by ownerID.
func (s store) createRoom(ctx context.Context, name, roomType, ownerID string) (room, error) {
	r := room{ID: uuid.NewString(), Name: name, Type: roomType, CreatedBy: ownerID, CreatedAt: now()}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO rooms (id, name, type, created_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $5)`, r.ID, r.Name, r.Type, r.CreatedBy, r.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO room_members (user_id, room_id, role, joined_at)
			VALUES ($1, $2, $3, $4)`, ownerID, r.ID, roleOwner, r.CreatedAt)
		return err
	})
	return r, err
}

// joinedRoom returns a room if userID is a member of it.
func (s store) joinedRoom(ctx context.Context, roomID, userID string) (joinedRoom, error) {
	return one[joinedRoom](ctx, s, `
		SELECT `+roomColumns+`, rm.role, rm.joined_at
		FROM rooms r JOIN room_members rm ON rm.room_id = r.id
		WHERE r.id = $1 AND rm.user_id = $2`, roomID, userID)
}

// joinedRooms returns the rooms of a user in the order they were joined.
func (s store) joinedRooms(ctx context.Context, userID string) ([]joinedRoom, error) {
	return many[joinedRoom](ctx, s, `
		SELECT `+roomColumns+`, rm.role, rm.joined_at
		FROM rooms r JOIN room_members rm ON rm.room_id = r.id
		WHERE rm.user_id = $1 ORDER BY rm.joined_at`, userID)
}

// searchRooms returns the rooms of a user, newest first.
func (s store) searchRooms(ctx context.Context, userID, search string, limit int) ([]room, error) {
	return many[room](ctx, s, `
		SELECT `+roomColumns+`
		FROM rooms r JOIN room_members rm ON rm.room_id = r.id
		WHERE rm.user_id = $1 AND r.name ILIKE '%' || $2 || '%'
		ORDER BY r.created_at DESC LIMIT $3`, userID, search, limit)
}

func (s store) deleteRoom(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM rooms WHERE id = $1`, id)
}

func (s store) members(ctx context.Context, roomID string) ([]member, error) {
	return many[member](ctx, s, `SELECT `+memberColumns+` FROM room_members WHERE room_id = $1 ORDER BY joined_at`, roomID)
}

func (s store) addMember(ctx context.Context, roomID, userID string) (member, error) {
	return one[member](ctx, s, `
		INSERT INTO room_members (user_id, room_id, role, joined_at)
		VALUES ($1, $2, $3, $4)
		RETURNING `+memberColumns, userID, roomID, roleMember, now())
}

func (s store) removeMember(ctx context.Context, roomID, userID string) error {
	return s.exec(ctx, `DELETE FROM room_members WHERE room_id = $1 AND user_id = $2`, roomID, userID)
}

// ban removes a user from a room and records the ban.
func (s store) ban(ctx context.Context, roomID, userID, bannedBy string) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO room_bans (user_id, room_id, banned_by, banned_at)
			VALUES ($1, $2, $3, $4)`, userID, roomID, bannedBy, now()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM room_members WHERE room_id = $1 AND user_id = $2`, roomID, userID)
		return err
	})
	return storeError(err)
}

func (s store) unban(ctx context.Context, roomID, userID string) error {
	return s.exec(ctx, `DELETE FROM room_bans WHERE room_id = $1 AND user_id = $2`, roomID, userID)
}

// ── messages ─────────────────────────────────────────────────────────

// messages returns up to limit messages of a room, oldest first. If before is
// the id of a message, only messages older than it are returned.
func (s store) messages(ctx context.Context, roomID, search, before string, limit int) ([]message, error) {
	return many[message](ctx, s, `
		SELECT `+messageColumns+`
		FROM messages m JOIN users u ON u.id = m.user_id
		WHERE m.room_id = $1
		  AND ($2 = '' OR m.content ILIKE '%' || $2 || '%')
		  AND m.created_at < COALESCE((SELECT created_at FROM messages WHERE id = NULLIF($3, '')::uuid), 'infinity')
		ORDER BY m.created_at LIMIT $4`, roomID, search, before, limit)
}

func (s store) message(ctx context.Context, id string) (message, error) {
	return one[message](ctx, s, `
		SELECT `+messageColumns+`
		FROM messages m JOIN users u ON u.id = m.user_id WHERE m.id = $1`, id)
}

func (s store) createMessage(ctx context.Context, roomID string, author user, content string) (message, error) {
	t := now()
	m := message{
		ID: uuid.NewString(), RoomID: roomID, UserID: author.ID, Username: author.Username,
		Content: content, CreatedAt: t, UpdatedAt: t,
	}
	err := s.exec(ctx, `
		INSERT INTO messages (id, room_id, user_id, content, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)`, m.ID, m.RoomID, m.UserID, m.Content, t)
	return m, err
}

func (s store) updateMessage(ctx context.Context, m message, content string) (message, error) {
	m.Content, m.UpdatedAt = content, now()
	return m, s.exec(ctx, `UPDATE messages SET content = $2, updated_at = $3 WHERE id = $1`, m.ID, m.Content, m.UpdatedAt)
}

func (s store) deleteMessage(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM messages WHERE id = $1`, id)
}
