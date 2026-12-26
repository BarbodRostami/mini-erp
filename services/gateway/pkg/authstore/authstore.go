// Package authstore ذخیره‌سازی PostgreSQL برای کاربران و نشست‌های gateway را
// فراهم می‌کند. فقط هش رمز عبور و هش توکن تازه‌سازی پذیرفته و ذخیره می‌شود و
// رمز خام هرگز به این پکیج نمی‌رسد.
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

// نقش‌های کاربر که در schema جدول gateway.users مجاز هستند.
const (
	RoleAdmin      = "admin"
	RoleAccountant = "accountant"
	RoleViewer     = "viewer"
)

// خطاهای sentinel که پیاده‌سازی‌های Store برمی‌گردانند.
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

// User یک سطر از جدول gateway.users است.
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

// Session یک سطر از جدول gateway.sessions است. RefreshTokenHash هش توکن
// تازه‌سازی است، نه خود توکن خام.
type Session struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	RefreshTokenHash string
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

// Store قرارداد ذخیره‌سازی کاربران و نشست‌های gateway است.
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

// PGStore پیاده‌سازی Store روی PostgreSQL با pgxpool.Pool است. جدول‌ها از
// طریق schema مربوط به gateway دسترسی دارند.
type PGStore struct {
	db querier
}

// New یک Store مبتنی بر pool برمی‌گرداند.
func New(pool *pgxpool.Pool) (*PGStore, error) {
	if pool == nil {
		return nil, errors.New("authstore: nil pool")
	}
	return &PGStore{db: pool}, nil
}

// CreateUser کاربر را با ID تولیدشده و زمان‌های تعیین‌شده توسط دیتابیس درج
// می‌کند. ID، CreatedAt و UpdatedAt ورودی نادیده گرفته می‌شوند.
func (s *PGStore) CreateUser(ctx context.Context, user User) (User, error) {
	id := uuid.New()
	created, err := scanUser(s.db.QueryRow(ctx, queryCreateUser,
		id, user.Username, user.PasswordHash, user.DisplayName, user.Role, user.IsActive))
	if err != nil {
		return User{}, mapError("create user", err)
	}
	return created, nil
}

// GetUserByID کاربر با ID داده‌شده را برمی‌گرداند یا ErrNotFound می‌دهد.
func (s *PGStore) GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	user, err := scanUser(s.db.QueryRow(ctx, queryGetUserByID, id))
	if err != nil {
		return User{}, mapError("get user by id", err)
	}
	return user, nil
}

// GetUserByUsername کاربر با نام کاربری داده‌شده را برمی‌گرداند یا ErrNotFound
// می‌دهد.
func (s *PGStore) GetUserByUsername(ctx context.Context, username string) (User, error) {
	user, err := scanUser(s.db.QueryRow(ctx, queryGetUserByUsername, username))
	if err != nil {
		return User{}, mapError("get user by username", err)
	}
	return user, nil
}

// ListUsers کاربران را به ترتیب زمان ایجاد برمی‌گرداند. limit نامثبت به ۵۰
// تبدیل می‌شود، limit حداکثر ۱۰۰ است و offset منفی صفر در نظر گرفته می‌شود.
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

// UpdateUser نام نمایشی، نقش و وضعیت فعال کاربر را به‌روزرسانی می‌کند،
// updated_at را جلو می‌برد و کاربر به‌روزشده را برمی‌گرداند یا ErrNotFound
// می‌دهد.
func (s *PGStore) UpdateUser(ctx context.Context, id uuid.UUID, displayName, role string, isActive bool) (User, error) {
	user, err := scanUser(s.db.QueryRow(ctx, queryUpdateUser, id, displayName, role, isActive))
	if err != nil {
		return User{}, mapError("update user", err)
	}
	return user, nil
}

// UpdateUserPassword هش رمز عبور کاربر را جایگزین می‌کند، updated_at را جلو
// می‌برد و اگر کاربر وجود نداشته باشد ErrNotFound برمی‌گرداند.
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

// CreateSession نشست را با ID تولیدشده و زمان ایجاد تعیین‌شده توسط دیتابیس درج
// می‌کند. ID، RevokedAt و CreatedAt ورودی نادیده گرفته می‌شوند.
func (s *PGStore) CreateSession(ctx context.Context, session Session) (Session, error) {
	id := uuid.New()
	created, err := scanSession(s.db.QueryRow(ctx, queryCreateSession,
		id, session.UserID, session.RefreshTokenHash, session.ExpiresAt))
	if err != nil {
		return Session{}, mapError("create session", err)
	}
	return created, nil
}

// GetSessionByID نشست با ID داده‌شده را برمی‌گرداند یا ErrNotFound می‌دهد.
func (s *PGStore) GetSessionByID(ctx context.Context, id uuid.UUID) (Session, error) {
	session, err := scanSession(s.db.QueryRow(ctx, queryGetSessionByID, id))
	if err != nil {
		return Session{}, mapError("get session by id", err)
	}
	return session, nil
}

// GetSessionByRefreshHash نشست منطبق با هش توکن تازه‌سازی را برمی‌گرداند یا
// ErrNotFound می‌دهد.
func (s *PGStore) GetSessionByRefreshHash(ctx context.Context, refreshHash string) (Session, error) {
	session, err := scanSession(s.db.QueryRow(ctx, queryGetSessionByRefreshHash, refreshHash))
	if err != nil {
		return Session{}, mapError("get session by refresh hash", err)
	}
	return session, nil
}

// UpdateSessionRefresh هش توکن تازه‌سازی و زمان انقضای نشست را تغییر می‌دهد.
// اگر نشست وجود نداشته باشد ErrNotFound و اگر هش جدید متعلق به نشست دیگری
// باشد ErrConflict برمی‌گرداند.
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

// RevokeSession نشست را باطل می‌کند و زمان ابطال قبلی را حفظ می‌کند. اگر نشست
// وجود نداشته باشد ErrNotFound برمی‌گرداند.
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

// RevokeUserSessionsExcept همه نشست‌های فعال userID به‌جز exceptSessionID را
// باطل می‌کند. اگر هیچ نشستی باطل نشود هم موفق محسوب می‌شود.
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
