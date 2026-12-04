package database

import (
	"path/filepath"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/forceu/gokapi/internal/configuration/database/dbabstraction"
	"github.com/forceu/gokapi/internal/models"
)

func TestTotpDatabaseMigration(t *testing.T) {
	redisServer := miniredis.RunT(t)
	source := models.DbConnection{Type:dbabstraction.TypeSqlite, HostUrl:filepath.Join(t.TempDir(), "source.sqlite")}
	redisConfig := models.DbConnection{Type:dbabstraction.TypeRedis, HostUrl:redisServer.Addr(), RedisPrefix:"mfa_migration:"}
	destination := models.DbConnection{Type:dbabstraction.TypeSqlite, HostUrl:filepath.Join(t.TempDir(), "destination.sqlite")}
	db, err := dbabstraction.GetNew(source)
	if err != nil {
		t.Fatal(err)
	}
	db.SaveUser(models.User{Id:50, Name:"migrate-mfa"}, false)
	state := models.TotpCredential{Revision:"revision", Generation:"generation", EncryptedSecret:[]byte("ciphertext"), LastUsedStep:20, RecoveryCodeHashes:[]string{"hash"},
		PasskeyUserHandle: []byte("stable-handle"),
		Passkeys: []models.PasskeyCredential{{ID: "credential", RPID: "example.test", Name: "Device", Data: []byte("{}"), CreatedAt: 123, LastUsedAt: 456}},
		SecurityChangedAt: 1234}
	if ok, err := db.CompareAndSwapTotp(50, "", state); err != nil || !ok {
		t.Fatal("could not write source state", err)
	}
	db.Close()
	Migrate(source, redisConfig)
	Migrate(redisConfig, destination)
	db, err = dbabstraction.GetNew(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stored, err := db.GetTotp(50)
	if err != nil || stored.Generation != state.Generation || stored.Revision != state.Revision || string(stored.EncryptedSecret) != "ciphertext" || stored.LastUsedStep != 20 || len(stored.RecoveryCodeHashes) != 1 ||
		string(stored.PasskeyUserHandle) != "stable-handle" || len(stored.Passkeys) != 1 ||
		stored.Passkeys[0].ID != "credential" || stored.Passkeys[0].LastUsedAt != 456 ||
		stored.SecurityChangedAt != 1234 {
		t.Fatal("MFA state was not preserved through migration", err)
	}
}
