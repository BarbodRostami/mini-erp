// Package auth احراز هویت gateway را پیاده‌سازی می‌کند: ورود با رمز عبور، ایجاد
// نشست، صدور توکن دسترسی و مقداردهی اولیه کاربر مدیر.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/passwordhash"
)

const (
	// DefaultAccessTokenTTL عمر پیش‌فرض توکن‌های دسترسی است.
	DefaultAccessTokenTTL = 15 * time.Minute
	// DefaultRefreshTokenTTL عمر پیش‌فرض توکن‌های تازه‌سازی است.
	DefaultRefreshTokenTTL = 7 * 24 * time.Hour

	refreshTokenBytes = 32
)

var (
	// ErrInvalidCredentials وقتی نام کاربری وجود نداشته باشد یا رمز عبور مطابقت
	// نداشته باشد برگردانده می‌شود.
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	// ErrInactiveUser وقتی اطلاعات ورود درست باشد اما حساب کاربر غیرفعال باشد
	// برگردانده می‌شود.
	ErrInactiveUser = errors.New("auth: inactive user")
	// ErrInvalidRefreshToken برای توکن تازه‌سازی نامعتبر، ناموجود، باطل‌شده،
	// منقضی یا متعلق به کاربر غیرفعال است.
	ErrInvalidRefreshToken = errors.New("auth: invalid refresh token")
	// ErrInvalidCurrentPassword وقتی رمز عبور فعلی در تغییر رمز نادرست باشد
	// برگردانده می‌شود.
	ErrInvalidCurrentPassword = errors.New("auth: invalid current password")
)

// LoginResult نتیجه یک ورود موفق است.
type LoginResult struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	User         authstore.User
}

// Service سرویس احراز هویت است که توسط کنترلرهای HTTP استفاده می‌شود.
type Service interface {
	Login(ctx context.Context, username, password string) (LoginResult, error)
	Refresh(ctx context.Context, refreshToken string) (LoginResult, error)
	Logout(ctx context.Context, sessionID uuid.UUID) error
	ChangePassword(ctx context.Context, userID, currentSessionID uuid.UUID, currentPassword, newPassword string) error
}

type service struct {
	store      authstore.Store
	signer     *Signer
	refreshTTL time.Duration
	now        func() time.Time
}

// NewService یک Service مبتنی بر store و signer می‌سازد. refreshTTL باید
// مثبت باشد.
func NewService(store authstore.Store, signer *Signer, refreshTTL time.Duration) (Service, error) {
	if store == nil {
		return nil, errors.New("auth: nil store")
	}
	if signer == nil {
		return nil, errors.New("auth: nil signer")
	}
	if refreshTTL <= 0 {
		return nil, errors.New("auth: refresh token ttl must be positive")
	}
	return &service{
		store:      store,
		signer:     signer,
		refreshTTL: refreshTTL,
		now:        time.Now,
	}, nil
}

// Login نام کاربری را نرمال‌سازی می‌کند، هش رمز argon2id را بررسی می‌کند، نشستی
// با توکن تازه‌سازی هش‌شده می‌سازد و یک توکن دسترسی EdDSA صادر می‌کند.
func (s *service) Login(ctx context.Context, username, password string) (LoginResult, error) {
	normalized := normalizeUsername(username)

	user, err := s.store.GetUserByUsername(ctx, normalized)
	if err != nil {
		if errors.Is(err, authstore.ErrNotFound) {
			return LoginResult{}, ErrInvalidCredentials
		}
		return LoginResult{}, fmt.Errorf("auth: get user: %w", err)
	}

	ok, err := passwordhash.Verify(password, user.PasswordHash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("auth: verify password: %w", err)
	}
	if !ok {
		return LoginResult{}, ErrInvalidCredentials
	}
	if !user.IsActive {
		return LoginResult{}, ErrInactiveUser
	}

	rawRefresh, refreshHash, err := newRefreshToken()
	if err != nil {
		return LoginResult{}, err
	}

	now := s.now().UTC()
	session, err := s.store.CreateSession(ctx, authstore.Session{
		UserID:           user.ID,
		RefreshTokenHash: refreshHash,
		ExpiresAt:        now.Add(s.refreshTTL),
	})
	if err != nil {
		return LoginResult{}, fmt.Errorf("auth: create session: %w", err)
	}

	accessToken, err := s.signer.IssueAccessToken(user, session.ID)
	if err != nil {
		// پاک‌سازی تلاش‌بهینه تا خطای امضا نشست بلااستفاده باقی نگذارد.
		_ = s.store.RevokeSession(context.WithoutCancel(ctx), session.ID)
		return LoginResult{}, fmt.Errorf("auth: issue access token: %w", err)
	}

	return LoginResult{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		ExpiresIn:    int(s.signer.AccessTTL() / time.Second),
		User:         user,
	}, nil
}

func newRefreshToken() (raw, hash string, err error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("auth: generate refresh token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, hashRefreshToken(raw), nil
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

// EnsureAdmin وقتی کاربری با این نام کاربری وجود ندارد یک کاربر مدیر فعال
// می‌سازد. اگر کاربر از قبل وجود داشته باشد دست‌نخورده می‌ماند تا فراخوانی
// idempotent باشد. رمز عبور قبل از ذخیره هش می‌شود و هرگز لاگ نمی‌شود.
func EnsureAdmin(ctx context.Context, store authstore.Store, username, password, displayName string) error {
	if store == nil {
		return errors.New("auth: nil store")
	}
	normalized := normalizeUsername(username)
	if normalized == "" {
		return errors.New("auth: admin username is required")
	}
	if password == "" {
		return errors.New("auth: admin password is required")
	}

	_, err := store.GetUserByUsername(ctx, normalized)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, authstore.ErrNotFound):
		// مدیر هنوز وجود ندارد؛ پایین‌تر ساخته می‌شود.
	default:
		return fmt.Errorf("auth: lookup admin user: %w", err)
	}

	hash, err := passwordhash.Hash(password)
	if err != nil {
		return fmt.Errorf("auth: hash admin password: %w", err)
	}

	_, err = store.CreateUser(ctx, authstore.User{
		Username:     normalized,
		PasswordHash: hash,
		DisplayName:  displayName,
		Role:         authstore.RoleAdmin,
		IsActive:     true,
	})
	if err != nil {
		if errors.Is(err, authstore.ErrConflict) {
			// نمونه دیگری مدیر را هم‌زمان ساخته است.
			return nil
		}
		return fmt.Errorf("auth: create admin user: %w", err)
	}
	return nil
}

// Refresh توکن تازه‌سازی را با هش SHA-256 در store پیدا می‌کند و در صورت معتبر
// بودن نشست و فعال بودن کاربر، توکن تازه‌سازی را در همان نشست می‌چرخاند و یک
// توکن دسترسی جدید با همان شناسه نشست صادر می‌کند.
func (s *service) Refresh(ctx context.Context, refreshToken string) (LoginResult, error) {
	if refreshToken == "" {
		return LoginResult{}, ErrInvalidRefreshToken
	}

	session, err := s.store.GetSessionByRefreshHash(ctx, hashRefreshToken(refreshToken))
	if err != nil {
		if errors.Is(err, authstore.ErrNotFound) {
			return LoginResult{}, ErrInvalidRefreshToken
		}
		return LoginResult{}, fmt.Errorf("auth: get session by refresh hash: %w", err)
	}

	now := s.now().UTC()
	if session.RevokedAt != nil || !session.ExpiresAt.After(now) {
		return LoginResult{}, ErrInvalidRefreshToken
	}

	user, err := s.store.GetUserByID(ctx, session.UserID)
	if err != nil {
		if errors.Is(err, authstore.ErrNotFound) {
			return LoginResult{}, ErrInvalidRefreshToken
		}
		return LoginResult{}, fmt.Errorf("auth: get user for refresh: %w", err)
	}
	if !user.IsActive {
		return LoginResult{}, ErrInvalidRefreshToken
	}

	rawRefresh, refreshHash, err := newRefreshToken()
	if err != nil {
		return LoginResult{}, err
	}
	accessToken, err := s.signer.IssueAccessToken(user, session.ID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("auth: issue access token: %w", err)
	}
	if err := s.store.UpdateSessionRefresh(ctx, session.ID, refreshHash, now.Add(s.refreshTTL)); err != nil {
		if errors.Is(err, authstore.ErrNotFound) {
			return LoginResult{}, ErrInvalidRefreshToken
		}
		return LoginResult{}, fmt.Errorf("auth: update session refresh: %w", err)
	}

	return LoginResult{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		ExpiresIn:    int(s.signer.AccessTTL() / time.Second),
		User:         user,
	}, nil
}

// Logout نشست فعلی را باطل می‌کند. اگر نشست از قبل وجود نداشته باشد، خروج
// موفق در نظر گرفته می‌شود.
func (s *service) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if sessionID == uuid.Nil {
		return errors.New("auth: session id is required")
	}
	if err := s.store.RevokeSession(ctx, sessionID); err != nil {
		if errors.Is(err, authstore.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("auth: revoke session: %w", err)
	}
	return nil
}

// ChangePassword رمز عبور فعلی را بررسی می‌کند، هش رمز جدید را ذخیره می‌کند و
// همه نشست‌های دیگر کاربر را به‌جز نشست فعلی باطل می‌کند.
func (s *service) ChangePassword(ctx context.Context, userID, currentSessionID uuid.UUID, currentPassword, newPassword string) error {
	if userID == uuid.Nil || currentSessionID == uuid.Nil {
		return errors.New("auth: user id and session id are required")
	}

	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("auth: get user: %w", err)
	}

	ok, err := passwordhash.Verify(currentPassword, user.PasswordHash)
	if err != nil {
		return fmt.Errorf("auth: verify current password: %w", err)
	}
	if !ok {
		return ErrInvalidCurrentPassword
	}

	hash, err := passwordhash.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("auth: hash new password: %w", err)
	}
	if err := s.store.UpdateUserPassword(ctx, userID, hash); err != nil {
		return fmt.Errorf("auth: update password: %w", err)
	}
	if err := s.store.RevokeUserSessionsExcept(ctx, userID, currentSessionID); err != nil {
		return fmt.Errorf("auth: revoke other sessions: %w", err)
	}
	return nil
}
