// Package middlewares provides HTTP middlewares for the gateway.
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

// UserFromContext returns the authenticated user stored by AuthMiddleware.
func UserFromContext(ctx context.Context) (authstore.User, bool) {
	if ctx == nil {
		return authstore.User{}, false
	}
	user, ok := ctx.Value(userContextKey).(authstore.User)
	return user, ok
}

// SessionIDFromContext returns the authenticated session ID stored by
// AuthMiddleware.
func SessionIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	if ctx == nil {
		return uuid.Nil, false
	}
	id, ok := ctx.Value(sessionIDContextKey).(uuid.UUID)
	return id, ok
}

// AuthMiddleware authenticates requests carrying an
// "Authorization: Bearer <token>" header. It verifies the access token with
// publicKey, loads the session referenced by sid and checks that the session
// belongs to the same user, is not revoked and has not expired, then loads the
// user and checks that it exists and is active. On success the user and session
// ID are stored in the request context. Authentication failures respond with a
// 401 xerror envelope; unexpected store errors respond with 500.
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
