package passkey

import (
	"crypto/sha256"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const maxPending = 10000

type Pending struct {
	Kind string
	UserID int
	Generation string
	PasswordHash string
	Name string
	Origin string
	Session webauthn.SessionData
	StartedAt int64
	Expires time.Time
}

var pendingStore = struct {
	sync.Mutex
	items map[[32]byte]Pending
	lastCleanup time.Time
}{items: make(map[[32]byte]Pending)}

// Put stores a short-lived ceremony under a random, hashed bearer token.
func Put(p Pending) (string, bool) {
	now := time.Now()
	p.Expires = now.Add(Lifetime)
	token := newRevision()
	pendingStore.Lock()
	defer pendingStore.Unlock()
	if now.Sub(pendingStore.lastCleanup) >= time.Minute || len(pendingStore.items) >= maxPending {
		for hash, value := range pendingStore.items {
			if !now.Before(value.Expires) { delete(pendingStore.items, hash) }
		}
		pendingStore.lastCleanup = now
	}
	if len(pendingStore.items) >= maxPending { return "", false }
	pendingStore.items[sha256.Sum256([]byte(token))] = p
	return token, true
}

// Claim consumes a challenge atomically, including failed verification attempts.
func Claim(token, kind string) (Pending, bool) {
	hash := sha256.Sum256([]byte(token))
	pendingStore.Lock()
	defer pendingStore.Unlock()
	p, ok := pendingStore.items[hash]
	delete(pendingStore.items, hash)
	return p, ok && p.Kind == kind && time.Now().Before(p.Expires)
}

func Delete(token string) {
	pendingStore.Lock()
	delete(pendingStore.items, sha256.Sum256([]byte(token)))
	pendingStore.Unlock()
}
