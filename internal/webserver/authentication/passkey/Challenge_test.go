package passkey

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"bytes"
)

func TestHandle(t *testing.T) {
	a, b := NewHandle(42), NewHandle(42)
	if len(a) != 40 || bytes.Equal(a, b) { t.Fatal("handles must be unique") }
	if id, ok := UserID(a); id != 42 || !ok { t.Fatal("handle lookup failed") }
	if _, ok := UserID(a[:8]); ok { t.Fatal("truncated handle accepted") }
}

func TestChallengeSingleUse(t *testing.T) {
	token, ok := Put(Pending{Kind:"login"})
	if !ok { t.Fatal("challenge not stored") }
	var count atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok := Claim(token, "login"); ok { count.Add(1) }
		}()
	}
	wg.Wait()
	if count.Load() != 1 { t.Fatalf("claimed %d times", count.Load()) }
	wrong, _ := Put(Pending{Kind:"register"})
	if _, ok := Claim(wrong, "login"); ok { t.Fatal("wrong ceremony accepted") }
	deleted, _ := Put(Pending{Kind:"login"})
	Delete(deleted)
	if _, ok := Claim(deleted, "login"); ok { t.Fatal("deleted challenge accepted") }
}

func TestChallengeExpiry(t *testing.T) {
	token, ok := Put(Pending{Kind:"login"})
	if !ok { t.Fatal("challenge not stored") }
	pendingStore.Lock()
	for hash, value := range pendingStore.items {
		value.Expires = time.Now().Add(-time.Second)
		pendingStore.items[hash] = value
	}
	pendingStore.Unlock()
	if _, ok := Claim(token, "login"); ok { t.Fatal("expired challenge accepted") }
}
