// Package requestid انتشار request ID را برای درخواست‌های HTTP فراهم می‌کند.
package requestid

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
)

const (
	// Header هدر HTTP است که برای انتشار request ID استفاده می‌شود.
	Header = "X-Request-ID"
	// MaxLength حداکثر طول قابل‌قبول request ID ورودی است.
	MaxLength = 128
)

type contextKey struct{}

// FromContext request ID ذخیره‌شده در ctx را یا رشته خالی برمی‌گرداند.
func FromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(contextKey{}).(string)
	return id
}

// WithContext یک کپی از ctx با id به‌عنوان request ID برمی‌گرداند.
func WithContext(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// Valid گزارش می‌دهد آیا id یک request ID امن و غیرخالی است: بین ۱ تا MaxLength
// کاراکتر از [A-Za-z0-9._-].
func Valid(id string) bool {
	if id == "" || len(id) > MaxLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isLetter && !isDigit && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

// New یک UUID تصادفی تازه (نسخه ۴) برمی‌گرداند.
func New() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand.Read روی پلتفرم‌های پشتیبانی‌شده هرگز شکست نمی‌خورد؛ بدون
		// تصادفی‌بودن هیچ request ID امنی برای تولید وجود ندارد.
		panic("requestid: crypto/rand failed: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Middleware هدر X-Request-ID معتبر ورودی را دوباره استفاده می‌کند یا UUID جدیدی
// می‌سازد، آن را از طریق context درخواست در دسترس قرار می‌دهد و در هدر
// X-Request-ID پاسخ برمی‌گرداند.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(Header)
		if !Valid(id) {
			id = New()
		}
		w.Header().Set(Header, id)
		next.ServeHTTP(w, r.WithContext(WithContext(r.Context(), id)))
	})
}
