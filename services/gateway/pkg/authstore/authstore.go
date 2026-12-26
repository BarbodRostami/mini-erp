// Package authstore provides PostgreSQL-backed storage for gateway users and
// sessions. Only password and refresh-token hashes are accepted and stored;
// raw secrets never reach this package.
package authstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User roles allowed by the gateway.users schema.
const (
	RoleAdmin      = "admin"
	RoleAccountant = "accountant"
	RoleViewer     = "viewer"
)

// Sentinel errors returned by Store implementations.
var (
	ErrNotFound = errors.New("authstore: not found")
	ErrConflict = errors.New("authstore: conflict")
)

const (
	userColumns    = "id, username, password_hash, display_name, role, is_active, created_at, updated_at"
	sessionColumns = "id, user_id, refresh_token_hash, expires_at, revoked_at, created_at"

	queryCreateUser = "INSERT INTO gateway.users (id, username, password_hash, display_name, role, is_active) " +
		"VALUES ($1, $2, $3, $4, $5, $6) RETURNING " + userColumns
	queryGetUserByID       = "SELECT " + userColumns + " FROM gateway.users WHERE id = $1"
	queryGetUserByUsername = "SELECT " + userColumns + " FROM gateway.users WHERE username = $1"
	queryListUsers         = "SELECT " + userColumns + " FROM gateway.users " +
		"ORDER BY created_at ASC, id ASC LIMIT $1 OFFSET $2"
	queryUpdateUser = "UPDATE gateway.users " +
		"SET display_name = $2, role = $3, is_active = $4, updated_at = now() " +
		"WHERE id = $1 RETURNING " + userColumns
	queryUpdateUserPassword = "UPDATE gateway.users " +
		"SET password_hash = $2, updated_at = now() WHERE id = $1"

	queryCreateSession = "INSERT INTO gateway.sessions (id, user_id, refresh_token_hash, expires_at) " +
		"VALUES ($1, $2, $3, $4) RETURNING " + sessionColumns
	queryGetSessionByID          = "SELECT " + sessionColumns + " FROM gateway.sessions WHERE id = $1"
	queryGetSessionByRefreshHash = "SELECT " + sessionColumns + " FROM gateway.sessions WHERE refresh_token_hash = $1"
	queryUpdateSessionRefresh    = "UPDATE gateway.sessions " +
		"SET refresh_token_hash = $2, expires_at = $3 WHERE id = $1"
	queryRevokeSession = "UPDATE gateway.sessions " +
		"SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1"
	queryRevokeUserSessionsExcept = "UPDATE gateway.sessions " +
		"SET revoked_at = now() WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL"

	defaultListLimit = 50
	maxListLimit     = 100

	uniqueViolationCode = "23505"
)

// User is a row of gateway.users.
type User struct {
	ID           uuid.UUID
	Username     string
	PasswordHash string
	DisplayName  string
	Role         string
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Session is a row of gateway.sessions. RefreshTokenHash is the hash of a
// refresh token, never the raw token.
type Session struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	RefreshTokenHash string
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

// Store is the persistence contract for gateway users and sessions.
type Store interface {
	CreateUser(ctx context.Context, user User) (User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	ListUsers(ctx context.Context, limit, offset int) ([]User, error)
	UpdateUser(ctx context.Context, id uuid.UUID, displayName, role string, isActive bool) (User, error)
	UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error

	CreateSession(ctx context.Context, session Session) (Session, error)
	GetSessionByID(ctx context.Context, id uuid.UUID) (Session, error)
	GetSessionByRefreshHash(ctx context.Context, refreshHash string) (Session, error)
	UpdateSessionRefresh(ctx context.Context, id uuid.UUID, refreshHash string, expiresAt time.Time) error
	RevokeSession(ctx context.Context, id uuid.UUID) error
	RevokeUserSessionsExcept(ctx context.Context, userID, exceptSessionID uuid.UUID) error
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

var _ Store = (*PGStore)(nil)

// PGStore implements Store on PostgreSQL using a pgxpool.Pool. Tables are
// accessed through the gateway schema.
type PGStore struct {
	db querier
}

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) (*PGStore, error) {
	if pool == nil {
		return nil, errors.New("authstore: nil pool")
	}
	return &PGStore{db: pool}, nil
}

// CreateUser inserts user with a generated ID and database-assigned
// timestamps. Any ID, CreatedAt, or UpdatedAt on user is ignored.
func (s *PGStore) CreateUser(ctx context.Context, user User) (User, error) {
	id := uuid.New()
	created, err := scanUser(s.db.QueryRow(ctx, queryCreateUser,
		id, user.Username, user.PasswordHash, user.DisplayName, user.Role, user.IsActive))
	if err != nil {
		return User{}, mapError("create user", err)
	}
	return created, nil
}

// GetUserByID returns the user with the given ID or ErrNotFound.
func (s *PGStore) GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	user, err := scanUser(s.db.QueryRow(ctx, queryGetUserByID, id))
	if err != nil {
		return User{}, mapError("get user by id", err)
	}
	return user, nil
}

// GetUserByUsername returns the user with the given username or ErrNotFound.
func (s *PGStore) GetUserByUsername(ctx context.Context, username string) (User, error) {
	user, err := scanUser(s.db.QueryRow(ctx, queryGetUserByUsername, username))
	if err != nil {
		return User{}, mapError("get user by username", err)
	}
	return user, nil
}

// ListUsers returns users ordered by creation time. A non-positive limit
// defaults to 50, limit is capped at 100, and a negative offset is treated
// as zero.
func (s *PGStore) ListUsers(ctx context.Context, limit, offset int) ([]User, error) {
	limit, offset = normalizeListParams(limit, offset)
	rows, err := s.db.Query(ctx, queryListUsers, limit, offset)
	if err != nil {
		return nil, mapError("list users", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, mapError("list users", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, mapError("list users", err)
	}
	return users, nil
}

// UpdateUser updates a user's display name, role, and active flag, bumps
// updated_at, and returns the updated user or ErrNotFound.
func (s *PGStore) UpdateUser(ctx context.Context, id uuid.UUID, displayName, role string, isActive bool) (User, error) {
	user, err := scanUser(s.db.QueryRow(ctx, queryUpdateUser, id, displayName, role, isActive))
	if err != nil {
		return User{}, mapError("update user", err)
	}
	return user, nil
}

// UpdateUserPassword replaces a user's password hash, bumps updated_at, and
// returns ErrNotFound when the user does not exist.
func (s *PGStore) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	tag, err := s.db.Exec(ctx, queryUpdateUserPassword, id, passwordHash)
	if err != nil {
		return mapError("update user password", err)
	}
	if tag.RowsAffected() == 0 {
		return mapError("update user password", pgx.ErrNoRows)
	}
	return nil
}

// CreateSession inserts session with a generated ID and database-assigned
// creation time. Any ID, RevokedAt, or CreatedAt on session is ignored.
func (s *PGStore) CreateSession(ctx context.Context, session Session) (Session, error) {
	id := uuid.New()
	created, err := scanSession(s.db.QueryRow(ctx, queryCreateSession,
		id, session.UserID, session.RefreshTokenHash, session.ExpiresAt))
	if err != nil {
		return Session{}, mapError("create session", err)
	}
	return created, nil
}

// GetSessionByID returns the session with the given ID or ErrNotFound.
func (s *PGStore) GetSessionByID(ctx context.Context, id uuid.UUID) (Session, error) {
	session, err := scanSession(s.db.QueryRow(ctx, queryGetSessionByID, id))
	if err != nil {
		return Session{}, mapError("get session by id", err)
	}
	return session, nil
}

// GetSessionByRefreshHash returns the session matching the refresh token hash
// or ErrNotFound.
func (s *PGStore) GetSessionByRefreshHash(ctx context.Context, refreshHash string) (Session, error) {
	session, err := scanSession(s.db.QueryRow(ctx, queryGetSessionByRefreshHash, refreshHash))
	if err != nil {
		return Session{}, mapError("get session by refresh hash", err)
	}
	return session, nil
}

// UpdateSessionRefresh rotates a session's refresh token hash and expiration.
// It returns ErrNotFound when the session does not exist and ErrConflict when
// the new hash belongs to another session.
func (s *PGStore) UpdateSessionRefresh(ctx context.Context, id uuid.UUID, refreshHash string, expiresAt time.Time) error {
	tag, err := s.db.Exec(ctx, queryUpdateSessionRefresh, id, refreshHash, expiresAt)
	if err != nil {
		return mapError("update session refresh", err)
	}
	if tag.RowsAffected() == 0 {
		return mapError("update session refresh", pgx.ErrNoRows)
	}
	return nil
}

// RevokeSession revokes a session, preserving an existing revocation time. It
// returns ErrNotFound when the session does not exist.
func (s *PGStore) RevokeSession(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, queryRevokeSession, id)
	if err != nil {
		return mapError("revoke session", err)
	}
	if tag.RowsAffected() == 0 {
		return mapError("revoke session", pgx.ErrNoRows)
	}
	return nil
}

// RevokeUserSessionsExcept revokes all active sessions of userID except
// exceptSessionID. It succeeds when no sessions are revoked.
func (s *PGStore) RevokeUserSessionsExcept(ctx context.Context, userID, exceptSessionID uuid.UUID) error {
	if _, err := s.db.Exec(ctx, queryRevokeUserSessionsExcept, userID, exceptSessionID); err != nil {
		return mapError("revoke user sessions except", err)
	}
	return nil
}

func scanUser(row interface{ Scan(dest ...any) error }) (User, error) {
	var user User
	err := row.Scan(
		&user.ID,
		&user.Username,
		&user.PasswordHash,
		&user.DisplayName,
		&user.Role,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		return User{}, err
	}
	return user, nil
}

func scanSession(row interface{ Scan(dest ...any) error }) (Session, error) {
	var session Session
	err := row.Scan(
		&session.ID,
		&session.UserID,
		&session.RefreshTokenHash,
		&session.ExpiresAt,
		&session.RevokedAt,
		&session.CreatedAt,
	)
	if err != nil {
		return Session{}, err
	}
	return session, nil
}

func normalizeListParams(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func mapError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %s", ErrNotFound, op)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode {
		return fmt.Errorf("%w: %s", ErrConflict, op)
	}
	return fmt.Errorf("authstore: %s: %w", op, err)
}
