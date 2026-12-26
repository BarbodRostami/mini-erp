package middlewares

import (
	"net/http"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

// RequireRole میان‌افزاری می‌سازد که فقط به کاربرانی که نقششان در roles است
// اجازه عبور می‌دهد. نقش کاربر از context درخواست خوانده می‌شود که
// AuthMiddleware آن را پر کرده است. اگر کاربری در context نباشد پاسخ 401 و اگر
// نقش کاربر مجاز نباشد پاسخ 403 با پاکت xerror برگردانده می‌شود.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		if role == "" {
			continue
		}
		allowed[role] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := UserFromContext(r.Context())
			if !ok {
				xerror.Write(w, r, xerror.Unauthorized())
				return
			}
			if _, ok := allowed[user.Role]; !ok {
				xerror.Write(w, r, xerror.Forbidden())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
