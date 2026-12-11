package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/encryption"
	"github.com/forceu/gokapi/internal/encryption/end2end"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/storage/chunking"
)

func TestPerUserEncryptionAPI(t *testing.T) {
	cfg := configuration.Get()
	old := cfg.Encryption.Level
	cfg.Encryption.Level = encryption.NoEncryption
	t.Cleanup(func() { cfg.Encryption.Level = old })

	plain := models.User{Id: 240001, Name: "policy-plain", UserLevel: models.UserLevelUser, EncryptionMode: models.EncryptionPlain}
	secure := models.User{Id: 240002, Name: "policy-e2ee", UserLevel: models.UserLevelUser, EncryptionMode: models.EncryptionE2EE}
	admin := models.User{Id: 240003, Name: "policy-admin", UserLevel: models.UserLevelAdmin, Permissions: models.UserPermissionAll}
	for _, user := range []models.User{plain, secure, admin} {
		database.SaveUser(user, false)
		t.Cleanup(func() {
			for _, file := range database.GetAllMetadata() {
				if file.UserId == user.Id {
					database.DeleteMetaData(file.Id)
				}
			}
			database.DeleteEnd2EndInfo(user.Id)
			database.DeleteUser(user.Id)
		})
	}
	key := func(user models.User, system bool, perms models.ApiPermission) string {
		k := generateNewKey(false, user.Id, "policy test", "")
		k.IsSystemKey = system
		k.Permissions = perms
		database.SaveApiKey(k)
		t.Cleanup(func() { database.DeleteApiKey(k.Id) })
		return k.Id
	}
	plainKey := key(plain, false, models.ApiPermUpload)
	secureKey := key(secure, false, models.ApiPermUpload | models.ApiPermManageUsers)
	browserKey := key(secure, true, models.ApiPermUpload)
	adminKey := key(admin, true, models.ApiPermManageUsers)
	call := func(route, key string, headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api"+route, nil)
		r.Header.Set("apikey", key)
		for name, value := range headers {
			r.Header.Set(name, value)
		}
		w := httptest.NewRecorder()
		Process(w, r)
		return w
	}
	check := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("status=%d, want=%d, body=%s", w.Code, status, w.Body.String())
		}
	}
	policy := func(mode string) map[string]string {
		return map[string]string{"userid": strconv.Itoa(secure.Id), "encryptionMode": mode}
	}
	check(call("/files/add", secureKey, nil), http.StatusForbidden)
	check(call("/chunk/add", secureKey, nil), http.StatusForbidden)
	check(call("/user/encryption", secureKey, policy("plain")), http.StatusUnauthorized)
	check(call("/user/encryption", adminKey, policy("invalid")), http.StatusBadRequest)
	check(call("/user/encryption", adminKey, map[string]string{"userid": strconv.Itoa(admin.Id), "encryptionMode": "plain"}), http.StatusForbidden)
	check(call("/info/config", secureKey, nil), http.StatusOK)
	var info struct {
		EndToEndEncryptionEnabled bool
		EncryptionMode string
		PlaintextUploadsAllowed bool
	}
	if err := json.Unmarshal(call("/info/config", secureKey, nil).Body.Bytes(), &info); err != nil || !info.EndToEndEncryptionEnabled || info.PlaintextUploadsAllowed || info.EncryptionMode != "e2ee" {
		t.Fatalf("invalid config response: %+v, %v", info, err)
	}

	cipher, err := encryption.GetRandomCipher()
	if err != nil { t.Fatal(err) }
	state, err := end2end.EncryptData(nil, cipher)
	if err != nil { t.Fatal(err) }
	database.SaveEnd2EndInfo(state, secure.Id)
	const uuid = "same-test-upload-uuid"
	payload := []byte("policy test data")
	// The storage test uses an opaque representation; actual WASM encryption
	// and authenticated decryption are covered by the browser test.
	ciphertext := []byte("opaque test ciphertext")
	writeChunk := func(userID int, encrypted bool, data []byte) {
		path := filepath.Join(cfg.DataDir, "chunk-"+chunking.ScopedID(userID, "", uuid, encrypted))
		if err := os.WriteFile(path, data, 0600); err != nil { t.Fatal(err) }
		t.Cleanup(func() { _ = os.Remove(path) })
	}
	writeChunk(plain.Id, false, payload)
	writeChunk(secure.Id, true, ciphertext)
	headers := func(size int, encrypted bool, owner int) map[string]string {
		return map[string]string{
			"uuid": uuid, "filename": "policy-test.txt", "filesize": strconv.Itoa(size),
			"realsize": strconv.Itoa(len(payload)), "isE2E": strconv.FormatBool(encrypted),
			"X-Gokapi-User": strconv.Itoa(owner),
		}
	}
	check(call("/chunk/complete", secureKey, headers(len(ciphertext), true, secure.Id)), http.StatusForbidden)
	check(call("/chunk/complete", browserKey, headers(len(payload), false, secure.Id)), http.StatusForbidden)
	check(call("/chunk/complete", browserKey, headers(len(ciphertext), true, plain.Id)), http.StatusForbidden)
	check(call("/chunk/complete", plainKey, headers(len(ciphertext), true, plain.Id)), http.StatusForbidden)
	check(call("/chunk/complete", plainKey, headers(len(payload), false, plain.Id)), http.StatusOK)
	check(call("/chunk/complete", browserKey, headers(len(ciphertext), true, secure.Id)), http.StatusOK)
	var plainFile, secureFile models.File
	for _, file := range database.GetAllMetadata() {
		switch file.UserId {
		case plain.Id: plainFile = file
		case secure.Id: secureFile = file
		}
	}
	if plainFile.Id == "" || secureFile.Id == "" || plainFile.Encryption.IsEncrypted || !secureFile.Encryption.IsEndToEndEncrypted || plainFile.SHA1 == secureFile.SHA1 {
		t.Fatalf("incorrect mixed file metadata: %+v / %+v", plainFile, secureFile)
	}
	for _, entry := range []struct{ file models.File; content []byte }{{plainFile, payload}, {secureFile, ciphertext}} {
		data, err := os.ReadFile(filepath.Join(cfg.DataDir, entry.file.SHA1))
		if err != nil || !bytes.Equal(data, entry.content) { t.Fatalf("unexpected stored data: %v", err) }
		t.Cleanup(func() { _ = os.Remove(filepath.Join(cfg.DataDir, entry.file.SHA1)) })
	}
	check(call("/user/encryption", adminKey, policy("plain")), http.StatusOK)
	check(call("/user/encryption", adminKey, policy("e2ee")), http.StatusOK)
	stored, ok := database.GetMetaDataById(secureFile.Id)
	recovery := database.GetEnd2EndInfo(secure.Id)
	if !ok || !stored.Encryption.IsEndToEndEncrypted || !bytes.Equal(recovery.Content, state.Content) {
		t.Fatal("policy change lost encrypted data or keys")
	}
	cfg.Encryption.Level = encryption.FullEncryptionStored
	check(call("/user/encryption", adminKey, policy("e2ee")), http.StatusBadRequest)
	cfg.Encryption.Level = encryption.NoEncryption
}
