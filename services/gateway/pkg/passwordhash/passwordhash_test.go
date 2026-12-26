package passwordhash

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	const password = "s3cret-password!"

	encoded, err := Hash(password)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if encoded == password || strings.Contains(encoded, password) {
		t.Fatalf("encoded hash must not contain plaintext password: %q", encoded)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$") {
		t.Fatalf("encoded hash = %q, want argon2id v=19 PHC prefix", encoded)
	}

	if ok, err := Verify(password, encoded); err != nil || !ok {
		t.Fatalf("Verify(correct password) = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := Verify("wrong-password", encoded); err != nil || ok {
		t.Fatalf("Verify(wrong password) = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestHashUsesRandomSalt(t *testing.T) {
	const password = "same-password"

	first, err := Hash(password)
	if err != nil {
		t.Fatalf("first Hash() error = %v", err)
	}
	second, err := Hash(password)
	if err != nil {
		t.Fatalf("second Hash() error = %v", err)
	}
	if first == second {
		t.Fatal("two hashes of the same password must differ")
	}

	_, salt1, _, err := decode(first)
	if err != nil {
		t.Fatalf("decode(first) error = %v", err)
	}
	_, salt2, _, err := decode(second)
	if err != nil {
		t.Fatalf("decode(second) error = %v", err)
	}
	if string(salt1) == string(salt2) {
		t.Fatal("salts must be random and differ between hashes")
	}
	if len(salt1) != saltLength {
		t.Fatalf("salt length = %d, want %d", len(salt1), saltLength)
	}

	for _, encoded := range []string{first, second} {
		if ok, err := Verify(password, encoded); err != nil || !ok {
			t.Fatalf("Verify() = (%v, %v), want (true, nil)", ok, err)
		}
	}
}

func TestVerifyRejectsTamperedHash(t *testing.T) {
	const password = "password"

	encoded, err := Hash(password)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	parts := strings.Split(encoded, "$")
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		t.Fatalf("decode key: %v", err)
	}
	key[0] ^= 0x01
	parts[5] = base64.RawStdEncoding.EncodeToString(key)
	tampered := strings.Join(parts, "$")

	ok, err := Verify(password, tampered)
	if err != nil {
		t.Fatalf("Verify(tampered) error = %v, want nil", err)
	}
	if ok {
		t.Fatal("Verify(tampered) = true, want false")
	}
}

func TestVerifyMalformed(t *testing.T) {
	encoded, err := Hash("password")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	parts := strings.Split(encoded, "$")
	salt, hash := parts[4], parts[5]
	shortSalt := base64.RawStdEncoding.EncodeToString([]byte("1234"))

	cases := []struct {
		name    string
		encoded string
	}{
		{name: "empty", encoded: ""},
		{name: "plaintext", encoded: "not-a-hash"},
		{name: "too few fields", encoded: "$argon2id$v=19$m=65536,t=3,p=2$" + salt},
		{name: "too many fields", encoded: encoded + "$extra"},
		{name: "missing leading separator", encoded: strings.TrimPrefix(encoded, "$")},
		{name: "wrong algorithm", encoded: strings.Replace(encoded, "$argon2id$", "$argon2i$", 1)},
		{name: "missing version", encoded: "$argon2id$m=65536,t=3,p=2$" + salt + "$" + hash},
		{name: "wrong version", encoded: strings.Replace(encoded, "$v=19$", "$v=16$", 1)},
		{name: "non-numeric version", encoded: strings.Replace(encoded, "$v=19$", "$v=abc$", 1)},
		{name: "missing parameter", encoded: "$argon2id$v=19$m=65536,t=3$" + salt + "$" + hash},
		{name: "unknown parameter", encoded: "$argon2id$v=19$m=65536,t=3,p=2,x=1$" + salt + "$" + hash},
		{name: "duplicate parameter", encoded: "$argon2id$v=19$m=65536,m=65536,t=3,p=2$" + salt + "$" + hash},
		{name: "non-numeric parameter", encoded: "$argon2id$v=19$m=many,t=3,p=2$" + salt + "$" + hash},
		{name: "zero memory", encoded: "$argon2id$v=19$m=0,t=3,p=2$" + salt + "$" + hash},
		{name: "zero iterations", encoded: "$argon2id$v=19$m=65536,t=0,p=2$" + salt + "$" + hash},
		{name: "zero parallelism", encoded: "$argon2id$v=19$m=65536,t=3,p=0$" + salt + "$" + hash},
		{name: "excessive memory", encoded: "$argon2id$v=19$m=99999999,t=3,p=2$" + salt + "$" + hash},
		{name: "invalid salt base64", encoded: "$argon2id$v=19$m=65536,t=3,p=2$!!!$" + hash},
		{name: "padded salt", encoded: "$argon2id$v=19$m=65536,t=3,p=2$" + salt + "=$" + hash},
		{name: "empty salt", encoded: "$argon2id$v=19$m=65536,t=3,p=2$$" + hash},
		{name: "short salt", encoded: "$argon2id$v=19$m=65536,t=3,p=2$" + shortSalt + "$" + hash},
		{name: "empty hash", encoded: "$argon2id$v=19$m=65536,t=3,p=2$" + salt + "$"},
		{name: "invalid hash base64", encoded: "$argon2id$v=19$m=65536,t=3,p=2$" + salt + "$!!!"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := Verify("password", tc.encoded)
			if ok {
				t.Fatal("Verify() = true, want false")
			}
			if err == nil {
				t.Fatal("Verify() error = nil, want error")
			}
			if !errors.Is(err, ErrInvalidHash) {
				t.Fatalf("Verify() error = %v, want ErrInvalidHash", err)
			}
		})
	}
}
