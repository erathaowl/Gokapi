package dbabstraction

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/forceu/gokapi/internal/models"
)

func TestTotpAtomicPersistence(t *testing.T) {
	redisServer := miniredis.RunT(t)
	for _, config := range []models.DbConnection{
		{Type: TypeSqlite, HostUrl: filepath.Join(t.TempDir(), "totp.sqlite")},
		{Type: TypeRedis, HostUrl: redisServer.Addr(), RedisPrefix: "totp_test:"},
	} {
		db, err := GetNew(config)
		if err != nil {
			t.Fatal(err)
		}
		db.SaveUser(models.User{Id: 42, Name: "mfa-test", UserLevel: models.UserLevelUser}, false)
		state, err := db.GetTotp(42)
		if err != nil || state.Revision != "" {
			t.Fatal("new user already has MFA state", err)
		}
		initial := models.TotpCredential{Revision: "initial", Generation: "generation", EncryptedSecret: []byte("encrypted"),
			PasskeyUserHandle: []byte("stable-handle"),
			Passkeys: []models.PasskeyCredential{{ID: "credential", RPID: "example.test", Name: "Device", Data: []byte("{}")}}}
		if ok, err := db.CompareAndSwapTotp(42, "", initial); err != nil || !ok {
			t.Fatal("enrollment failed", err)
		}
		var successes atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				next := initial
				next.Revision = "consumed"
				next.LastUsedStep = 100
				ok, err := db.CompareAndSwapTotp(42, initial.Revision, next)
				if err != nil {
					t.Error(err)
				}
				if ok {
					successes.Add(1)
				}
			}()
		}
		wg.Wait()
		if successes.Load() != 1 {
			t.Fatalf("expected one successful claim, got %d", successes.Load())
		}
		stored, err := db.GetTotp(42)
		if err != nil || stored.LastUsedStep != 100 || len(stored.Passkeys) != 1 || stored.Passkeys[0].ID != "credential" {
			t.Fatal("credential update not persisted", err)
		}
		db.Close()

		db, err = GetNew(config)
		if err != nil {
			t.Fatal(err)
		}
		stored, err = db.GetTotp(42)
		if err != nil || stored.Revision != "consumed" {
			t.Fatal("credential lost on reconnect", err)
		}
		if err = db.DeleteTotp(42); err != nil {
			t.Fatal(err)
		}
		stored, err = db.GetTotp(42)
		if err != nil || stored.Enabled() || stored.Revision != "" {
			t.Fatal("credential was not removed", err)
		}
		db.DeleteUser(42)
		if ok, err := db.CompareAndSwapTotp(42, "", initial); err != nil || ok {
			t.Fatal("credential added for missing user", err)
		}
		db.Close()
	}
}
