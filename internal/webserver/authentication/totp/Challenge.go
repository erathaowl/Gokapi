package totp

import (
	"crypto/sha256"
	"sync"
	"time"
)

const PendingLifetime = 5 * time.Minute
const PendingAttempts = 5
const maxPending = 10000

type Pending struct {
	Kind          string
	UserId        int
	PasswordHash  string
	ResetPassword bool
	Generation    string
	Secret        string
	Expires       time.Time
	Attempts      int
}

var pendingStore = struct {
	sync.Mutex
	items map[[32]byte]Pending
	lastCleanup time.Time
}{items: make(map[[32]byte]Pending)}

func NewPending(kind string, userId int, passwordHash string, resetPassword bool, generation string) Pending {
	return Pending{
		Kind: kind, UserId: userId, PasswordHash: passwordHash,
		ResetPassword: resetPassword, Generation: generation,
		Expires: time.Now().Add(PendingLifetime), Attempts: PendingAttempts,
	}
}

// PutPending stores only a hash of the bearer token. A retry gets a new token
// and keeps the original expiry and remaining attempts.
func PutPending(pending Pending) (string, bool) {
	now := time.Now()
	if pending.Attempts <= 0 || !now.Before(pending.Expires) {
		return "", false
	}
	token := randomToken()
	pendingStore.Lock()
	defer pendingStore.Unlock()
	if now.Sub(pendingStore.lastCleanup) >= time.Minute || len(pendingStore.items) >= maxPending {
		for hash, value := range pendingStore.items {
			if !now.Before(value.Expires) {
				delete(pendingStore.items, hash)
			}
		}
		pendingStore.lastCleanup = now
	}
	if len(pendingStore.items) >= maxPending {
		return "", false
	}
	pendingStore.items[sha256.Sum256([]byte(token))] = pending
	return token, true
}

// ReadPending optionally claims a challenge. Claiming is atomic and single-use.
func ReadPending(token, kind string, claim bool) (Pending, bool) {
	hash := sha256.Sum256([]byte(token))
	pendingStore.Lock()
	defer pendingStore.Unlock()
	pending, ok := pendingStore.items[hash]
	if !ok {
		return Pending{}, false
	}
	if !time.Now().Before(pending.Expires) || pending.Attempts <= 0 {
		delete(pendingStore.items, hash)
		return Pending{}, false
	}
	if pending.Kind != kind {
		return Pending{}, false
	}
	if claim {
		delete(pendingStore.items, hash)
		pending.Attempts--
	}
	return pending, true
}

func DeletePending(token string) {
	pendingStore.Lock()
	delete(pendingStore.items, sha256.Sum256([]byte(token)))
	pendingStore.Unlock()
}
