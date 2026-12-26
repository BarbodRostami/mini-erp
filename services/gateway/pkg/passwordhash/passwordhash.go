// Package passwordhash هش کردن و اعتبارسنجی رمز عبور با argon2id را در قالب
// رشته PHC فراهم می‌کند.
package passwordhash

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// ErrInvalidHash وقتی هش کدگذاری‌شده نامعتبر باشد یا از پارامترهای
// پشتیبانی‌نشده استفاده کند برگردانده می‌شود.
var ErrInvalidHash = errors.New("passwordhash: invalid encoded hash")

const (
	// پارامترهای پیش‌فرض argon2id: حافظه ۶۴ مگابایت، ۳ تکرار، ۲ lane.
	memory      uint32 = 64 * 1024
	iterations  uint32 = 3
	parallelism uint8  = 2

	saltLength = 16
	keyLength  = 32

	// کران‌های قابل‌قبول هنگام رمزگشایی هش کدگذاری‌شده تا هش خراب یا مخرب نتواند
	// مصرف حافظه یا CPU بیش‌ازحد ایجاد کند.
	maxMemory      uint32 = 1024 * 1024 // کیلوبایت، ۱ گیگابایت
	maxIterations  uint32 = 100
	maxParallelism uint8  = 16
	minSaltLength         = 8
	maxSaltLength         = 64
	minKeyLength          = 16
	maxKeyLength          = 64
)

// Hash یک هش argon2id از password با یک salt تصادفی تازه ۱۶ بایتی می‌سازد و در
// قالب رشته PHC برمی‌گرداند:
//
//	$argon2id$v=19$m=<memory>,t=<iterations>,p=<parallelism>$<salt>$<hash>
func Hash(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("passwordhash: generate salt: %w", err)
	}

	key := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, keyLength)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify گزارش می‌دهد آیا password با encoded مطابقت دارد یا نه. وقتی رمز مطابقت
// نداشته باشد (false, nil) برمی‌گرداند و وقتی encoded نامعتبر باشد یا از
// پارامترهای پشتیبانی‌نشده استفاده کند خطایی که ErrInvalidHash را می‌پوشاند
// برمی‌گرداند.
func Verify(password, encoded string) (bool, error) {
	params, salt, want, err := decode(encoded)
	if err != nil {
		return false, err
	}

	got := argon2.IDKey([]byte(password), salt, params.iterations, params.memory, params.parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

type params struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
}

func decode(encoded string) (params, []byte, []byte, error) {
	var zero params

	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" {
		return zero, nil, nil, fmt.Errorf("%w: expected PHC string with 5 fields", ErrInvalidHash)
	}
	if parts[1] != "argon2id" {
		return zero, nil, nil, fmt.Errorf("%w: unsupported algorithm %q", ErrInvalidHash, parts[1])
	}

	if !strings.HasPrefix(parts[2], "v=") {
		return zero, nil, nil, fmt.Errorf("%w: invalid version %q", ErrInvalidHash, parts[2])
	}
	version, err := strconv.ParseUint(strings.TrimPrefix(parts[2], "v="), 10, 32)
	if err != nil {
		return zero, nil, nil, fmt.Errorf("%w: invalid version %q", ErrInvalidHash, parts[2])
	}
	if version != argon2.Version {
		return zero, nil, nil, fmt.Errorf("%w: incompatible version %d", ErrInvalidHash, version)
	}

	p, err := parseParams(parts[3])
	if err != nil {
		return zero, nil, nil, err
	}

	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil {
		return zero, nil, nil, fmt.Errorf("%w: decode salt: %v", ErrInvalidHash, err)
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil {
		return zero, nil, nil, fmt.Errorf("%w: decode hash: %v", ErrInvalidHash, err)
	}

	if len(salt) < minSaltLength || len(salt) > maxSaltLength {
		return zero, nil, nil, fmt.Errorf("%w: salt length %d out of range", ErrInvalidHash, len(salt))
	}
	if len(key) < minKeyLength || len(key) > maxKeyLength {
		return zero, nil, nil, fmt.Errorf("%w: hash length %d out of range", ErrInvalidHash, len(key))
	}

	return p, salt, key, nil
}

func parseParams(s string) (params, error) {
	var (
		p                   params
		seenM, seenT, seenP bool
	)

	for _, field := range strings.Split(s, ",") {
		name, value, ok := strings.Cut(field, "=")
		if !ok {
			return params{}, fmt.Errorf("%w: invalid parameter %q", ErrInvalidHash, field)
		}
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return params{}, fmt.Errorf("%w: invalid parameter %q", ErrInvalidHash, field)
		}

		switch name {
		case "m":
			if seenM {
				return params{}, fmt.Errorf("%w: duplicate parameter m", ErrInvalidHash)
			}
			if n == 0 || n > uint64(maxMemory) {
				return params{}, fmt.Errorf("%w: memory %d out of range", ErrInvalidHash, n)
			}
			seenM = true
			p.memory = uint32(n)
		case "t":
			if seenT {
				return params{}, fmt.Errorf("%w: duplicate parameter t", ErrInvalidHash)
			}
			if n == 0 || n > uint64(maxIterations) {
				return params{}, fmt.Errorf("%w: iterations %d out of range", ErrInvalidHash, n)
			}
			seenT = true
			p.iterations = uint32(n)
		case "p":
			if seenP {
				return params{}, fmt.Errorf("%w: duplicate parameter p", ErrInvalidHash)
			}
			if n == 0 || n > uint64(maxParallelism) {
				return params{}, fmt.Errorf("%w: parallelism %d out of range", ErrInvalidHash, n)
			}
			seenP = true
			p.parallelism = uint8(n)
		default:
			return params{}, fmt.Errorf("%w: unknown parameter %q", ErrInvalidHash, name)
		}
	}

	if !seenM || !seenT || !seenP {
		return params{}, fmt.Errorf("%w: missing required parameter (m, t, p)", ErrInvalidHash)
	}
	return p, nil
}
