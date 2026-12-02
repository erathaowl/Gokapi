//go:build !integration && test

package main

import (
	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/models"
	"time"
	"github.com/forceu/gokapi/internal/environment/flagparser"
	"github.com/forceu/gokapi/internal/test"
	"github.com/forceu/gokapi/internal/test/testconfiguration"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	testconfiguration.Create(false)
	exitVal := m.Run()
	testconfiguration.Delete()
	os.Exit(exitVal)
}

func TestShowVersion(t *testing.T) {
	showVersion(flagparser.MainFlags{})
	osExit = test.ExitCode(t, 0)
	showVersion(flagparser.MainFlags{ShowVersion: true})
}

func TestNoResetPw(t *testing.T) {
	reconfigureServer(flagparser.MainFlags{})
}

func TestCreateSsl(t *testing.T) {
	test.FileDoesNotExist(t, "test/ssl.key")
	createSsl(flagparser.MainFlags{})
	test.FileDoesNotExist(t, "test/ssl.key")
	createSsl(flagparser.MainFlags{CreateSsl: true})
	test.FileExists(t, "test/ssl.key")
}

func TestResetTotpOffline(t *testing.T) {
	configuration.Load()
	configuration.ConnectDatabase()
	database.SaveUser(models.User{Id:99, Name:"cli-recovery", UserLevel:models.UserLevelUser}, false)
	state := models.TotpCredential{Revision:"initial", Generation:"previous", EncryptedSecret:[]byte("lost-key-ciphertext")}
	if ok, err := database.CompareAndSwapTotp(99, "", state); err != nil || !ok {
		t.Fatal("could not create MFA test credential", err)
	}
	database.SaveSession("cli-recovery-session", models.Session{UserId:99, ValidUntil:time.Now().Add(time.Hour).Unix()})
	database.SaveApiKey(models.ApiKey{Id:"cli-temp", PublicId:"cli-temp-public", UserId:99, IsSystemKey:true, Expiry:time.Now().Add(time.Minute).Unix()})
	database.Close()

	// The recovery command works even when the encryption key is unavailable.
	resetTotpOffline("cli-recovery")

	configuration.ConnectDatabase()
	defer database.Close()
	got, err := database.GetTotp(99)
	if err != nil || got.Enabled() || got.Generation == state.Generation {
		t.Fatal("offline recovery did not invalidate MFA", err)
	}
	if _, ok := database.GetSession("cli-recovery-session"); ok {
		t.Fatal("offline recovery did not revoke session")
	}
	if _, ok := database.GetApiKey("cli-temp"); ok {
		t.Fatal("offline recovery did not revoke temporary key")
	}
	database.DeleteUser(99)
}
