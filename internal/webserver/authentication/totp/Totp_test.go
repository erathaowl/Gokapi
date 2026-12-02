package totp

import (
	"bytes"
	"testing"
	"time"
)

func TestRFC6238(t *testing.T) {
	key := []byte("12345678901234567890")
	for _, v := range []struct{ seconds int64; want string }{
		{59, "94287082"}, {1111111109, "07081804"}, {1111111111, "14050471"},
		{1234567890, "89005924"}, {2000000000, "69279037"}, {20000000000, "65353130"},
	} {
		if got := hotp(key, uint64(v.seconds/Period), 8); got != v.want {
			t.Fatalf("RFC vector %d: got %s want %s", v.seconds, got, v.want)
		}
	}
}

func TestMatchStep(t *testing.T) {
	secret := base32Encoding.EncodeToString([]byte("12345678901234567890"))
	key, _ := base32Encoding.DecodeString(secret)
	now := time.Unix(3000, 0)
	code := hotp(key, 100, Digits)
	step, ok := matchStep(secret, code, now, 99)
	if !ok || step != 100 {
		t.Fatal("correct code was rejected")
	}
	if _, ok := matchStep(secret, code, now, 100); ok {
		t.Fatal("replayed code was accepted")
	}
	if _, ok := matchStep(secret, hotp(key, 101, Digits), now, 99); !ok {
		t.Fatal("one-step skew was rejected")
	}
	if _, ok := matchStep(secret, "abcdef", now, -1); ok {
		t.Fatal("non-numeric code was accepted")
	}
}

func TestSecretEncryption(t *testing.T) {
	key := randomBytes(32)
	secret := GenerateSecret()
	first, err := encryptSecret(key, 42, secret)
	if err != nil {
		t.Fatal(err)
	}
	second, err := encryptSecret(key, 42, secret)
	if err != nil || bytes.Equal(first, second) {
		t.Fatal("encryption did not use independent nonces")
	}
	if result, err := decryptSecret(key, 42, first); err != nil || result != secret {
		t.Fatal("secret roundtrip failed")
	}
	if _, err := decryptSecret(key, 43, first); err == nil {
		t.Fatal("credential was not bound to the user")
	}
	first[len(first)-1] ^= 1
	if _, err := decryptSecret(key, 42, first); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes := newRecoveryCodes()
	if len(codes) != RecoveryCount || len(hashes) != RecoveryCount {
		t.Fatal("incorrect recovery code count")
	}
	next, ok := consumeRecovery(hashes, codes[0])
	if !ok || len(next) != RecoveryCount-1 {
		t.Fatal("valid recovery code was rejected")
	}
	if _, ok := consumeRecovery(next, codes[0]); ok {
		t.Fatal("recovery code was reused")
	}
}

func TestPendingClaim(t *testing.T) {
	pending := NewPending("login", 42, "hash", false, "generation")
	token, ok := PutPending(pending)
	if !ok {
		t.Fatal("challenge creation failed")
	}
	if _, ok := ReadPending(token, "enroll", true); ok {
		t.Fatal("challenge type was not enforced")
	}
	got, ok := ReadPending(token, "login", true)
	if !ok || got.Attempts != PendingAttempts-1 {
		t.Fatal("claim failed")
	}
	if _, ok := ReadPending(token, "login", true); ok {
		t.Fatal("challenge was reused")
	}
	got.Expires = time.Now().Add(-time.Second)
	if _, ok := PutPending(got); ok {
		t.Fatal("expired challenge was accepted")
	}
}
