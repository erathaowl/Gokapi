package totp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	Period = 30
	Digits = 6
	RecoveryCount = 10
)

var base32Encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func randomBytes(size int) []byte {
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}
	return data
}

func randomToken() string {
	return hex.EncodeToString(randomBytes(32))
}

func GenerateSecret() string {
	return base32Encoding.EncodeToString(randomBytes(20))
}

func ProvisioningURI(issuer, username, secret string) string {
	issuer = strings.ReplaceAll(issuer, ":", " ")
	username = strings.ReplaceAll(username, ":", " ")
	uri := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + username}
	uri.RawQuery = url.Values{
		"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"},
		"digits": {"6"}, "period": {"30"},
	}.Encode()
	return uri.String()
}

// hotp implements RFC 4226 dynamic truncation, used by RFC 6238 TOTP.
func hotp(key []byte, step uint64, digits int) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], step)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := int(sum[len(sum)-1] & 15)
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	modulus := uint32(1000000)
	if digits == 8 {
		modulus = 100000000
	}
	return fmt.Sprintf("%0*d", digits, value%modulus)
}

func matchStep(secret, code string, now time.Time, lastUsed int64) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != Digits {
		return 0, false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	key, err := base32Encoding.DecodeString(secret)
	if err != nil || len(key) != 20 {
		return 0, false
	}
	step := now.Unix() / Period
	for candidate := step+1; candidate >= step-1; candidate-- {
		if candidate >= 0 && candidate > lastUsed &&
			subtle.ConstantTimeCompare([]byte(hotp(key, uint64(candidate), Digits)), []byte(code)) == 1 {
			return candidate, true
		}
	}
	return 0, false
}

func encryptSecret(key []byte, userId int, secret string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := randomBytes(aead.NonceSize())
	return aead.Seal(nonce, nonce, []byte(secret), []byte(fmt.Sprint(userId))), nil
}

func decryptSecret(key []byte, userId int, data []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < aead.NonceSize() + aead.Overhead() {
		return "", errors.New("invalid encrypted TOTP secret")
	}
	plain, err := aead.Open(nil, data[:aead.NonceSize()], data[aead.NonceSize():], []byte(fmt.Sprint(userId)))
	return string(plain), err
}

func recoveryHash(code string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	decoded, err := hex.DecodeString(normalized)
	if err != nil || len(decoded) != 16 {
		return ""
	}
	sum := sha256.Sum256(decoded)
	return hex.EncodeToString(sum[:])
}

func newRecoveryCodes() (codes, hashes []string) {
	for i := 0; i < RecoveryCount; i++ {
		code := hex.EncodeToString(randomBytes(16))
		display := code[:8]+"-"+code[8:16]+"-"+code[16:24]+"-"+code[24:]
		codes = append(codes, display)
		hashes = append(hashes, recoveryHash(display))
	}
	return codes, hashes
}

func consumeRecovery(hashes []string, code string) ([]string, bool) {
	hash := recoveryHash(code)
	if hash == "" {
		return nil, false
	}
	for i, stored := range hashes {
		if subtle.ConstantTimeCompare([]byte(stored), []byte(hash)) == 1 {
			remaining := append([]string(nil), hashes[:i]...)
			return append(remaining, hashes[i+1:]...), true
		}
	}
	return nil, false
}
