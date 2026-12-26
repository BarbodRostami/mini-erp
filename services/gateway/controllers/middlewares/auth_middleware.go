// Package middlewares میان‌افزارهای HTTP سرویس gateway را فراهم می‌کند.
package middlewares

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

type contextKey string

const (
	userContextKey      contextKey = "auth.user"
	sessionIDContextKey contextKey = "auth.session_id"
)

// UserFromContext کاربر احراز هویت‌شده‌ای را که AuthMiddleware در context قرار
// داده برمی‌گرداند.
func UserFromContext(ctx context.Context) (authstore.User, bool) {
	if ctx == nil {
		return authstore.User{}, false
	}
	user, ok := ctx.Value(userContextKey).(authstore.User)
	return user, ok
}

// SessionIDFromContext شناسه نشست احراز هویت‌شده‌ای را که AuthMiddleware در
// context قرار داده برمی‌گرداند.
func SessionIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	if ctx == nil {
		return uuid.Nil, false
	}
	id, ok := ctx.Value(sessionIDContextKey).(uuid.UUID)
	return id, ok
}

// AuthMiddleware درخواست‌هایی را که هدر "Authorization: Bearer <token>" دارند
// احراز هویت می‌کند. توکن دسترسی را با publicKey اعتبارسنجی می‌کند، نشست
// ارجاع‌شده با sid را از store می‌خواند و بررسی می‌کند که نشست متعلق به همان
// کاربر باشد، باطل نشده باشد و منقضی نشده باشد؛ سپس کاربر را می‌خواند و بررسی
// می‌کند که وجود داشته باشد و فعال باشد. در صورت موفقیت، کاربر و شناسه نشست در
// context درخواست قرار می‌گیرند. خطاهای احراز هویت پاسخ 401 با پاکت xerror
// می‌دهند و خطاهای غیرمنتظره store پاسخ 500.
func AuthMiddleware(store authstore.Store, publicKey ed25519.PublicKey) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				xerror.Write(w, r, xerror.Unauthorized())
				return
			}

			claims, err := authtoken.Verify(token, publicKey)
			if err != nil {
				if errors.Is(err, authtoken.ErrInvalidKey) {
					xerror.Write(w, r, xerror.Internal(err))
					return
				}
				xerror.Write(w, r, xerror.Unauthorized())
				return
			}

			userID, err := uuid.Parse(claims.Subject)
			if err != nil || userID == uuid.Nil {
				xerror.Write(w, r, xerror.Unauthorized())
				return
			}
			sessionID, err := uuid.Parse(claims.SessionID)
			if err != nil || sessionID == uuid.Nil {
				xerror.Write(w, r, xerror.Unauthorized())
				return
			}

			if store == nil {
				xerror.Write(w, r, xerror.Internal(errors.New("middlewares: nil auth store")))
				return
			}

			session, err := store.GetSessionByID(r.Context(), sessionID)
			if err != nil {
				if errors.Is(err, authstore.ErrNotFound) {
					xerror.Write(w, r, xerror.Unauthorized())
					return
				}
				xerror.Write(w, r, xerror.Internal(err))
				return
			}
			if session.UserID != userID || session.RevokedAt != nil || !session.ExpiresAt.After(time.Now()) {
				xerror.Write(w, r, xerror.Unauthorized())
				return
			}

			user, err := store.GetUserByID(r.Context(), userID)
			if err != nil {
				if errors.Is(err, authstore.ErrNotFound) {
					xerror.Write(w, r, xerror.Unauthorized())
					return
				}
				xerror.Write(w, r, xerror.Internal(err))
				return
			}
			if !user.IsActive {
				xerror.Write(w, r, xerror.Unauthorized())
				return
			}

			ctx := context.WithValue(r.Context(), userContextKey, user)
			ctx = context.WithValue(ctx, sessionIDContextKey, sessionID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	return parts[1], true
}
