//go:build test && !integration && browser

package webserver

import (
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"testing"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/encryption"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/sse"
)

func TestPerUserEncryptionBrowser(t *testing.T) {
	config := configuration.Get()
	oldURL, oldHTTPS := config.ServerUrl, mfaHTTPS
	oldLevel, oldChunkSize, oldFilename := config.Encryption.Level, config.ChunkSize, config.IncludeFilename
	config.Encryption.Level = encryption.NoEncryption
	config.ChunkSize = 1
	config.IncludeFilename = false
	t.Cleanup(func() {
		config.ServerUrl, mfaHTTPS = oldURL, oldHTTPS
		config.Encryption.Level, config.ChunkSize, config.IncludeFilename = oldLevel, oldChunkSize, oldFilename
	})
	const password = "policy-browser-password"
	for _, user := range []models.User{
		{Name: "policy-browser-plain", UserLevel: models.UserLevelUser, EncryptionMode: models.EncryptionPlain},
		{Name: "policy-browser-e2ee", UserLevel: models.UserLevelUser, EncryptionMode: models.EncryptionE2EE},
		{Name: "policy-browser-e2ee2", UserLevel: models.UserLevelUser, EncryptionMode: models.EncryptionE2EE},
		{Name: "policy-browser-admin", UserLevel: models.UserLevelAdmin, Permissions: models.UserPermissionAll},
	} {
		user.Password = configuration.HashPassword(password, false, "")
		database.SaveUser(user, true)
		saved, ok := database.GetUserByName(user.Name)
		if !ok { t.Fatal("missing test account") }
		t.Cleanup(func() {
			database.DeleteAllSessionsByUser(saved.Id)
			database.DeleteEnd2EndInfo(saved.Id)
			for _, file := range database.GetAllMetadata() {
				if file.UserId == saved.Id { database.DeleteMetaData(file.Id) }
			}
			database.DeleteUser(saved.Id)
		})
	}
	static, err := fs.Sub(staticFolderEmbedded, "web/static")
	if err != nil { t.Fatal(err) }
	mux := http.NewServeMux()
	mux.Handle("/", filesystemHandler(static))
	registerThemeRoutes(mux)
	mux.HandleFunc("/login", showLogin)
	mux.HandleFunc("/login/passkey/begin", beginPasskeyLogin)
	mux.HandleFunc("/login/passkey/finish", finishPasskeyLogin)
	mux.HandleFunc("/logout", doLogout)
	mux.HandleFunc("/logout_auto", doLogoutAuto)
	mux.HandleFunc("/admin", requireLogin(showAdminMenu, true, false))
	mux.HandleFunc("/users", requireLogin(showUserAdmin, true, false))
	mux.HandleFunc("/auth/token", requireLogin(handleGenerateAuthToken, false, false))
	mux.HandleFunc("/e2eSetup", requireLogin(showE2ESetup, true, false))
	mux.HandleFunc("/api/", processApi)
	mux.HandleFunc("/uploadChunk", requireLogin(uploadChunk, false, false))
	mux.HandleFunc("/uploadStatus", requireLogin(sse.GetStatusSSE, false, false))
	mux.HandleFunc("/e2e.wasm", serveE2EWasm)
	mux.HandleFunc("/main.wasm", serveDownloadWasm)
	mux.HandleFunc("/d", showDownload)
	mux.HandleFunc("/downloadFile", downloadFile)
	mux.HandleFunc("/error", showError)
	server := httptest.NewUnstartedServer(mux)
	origin := "https://localhost:" + strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)
	config.ServerUrl = origin + "/"
	mfaHTTPS = func() bool { return true }
	server.StartTLS()
	defer server.Close()
	cmd := exec.Command("node", "../../tests/encryption-browser.cjs", origin, password)
	output, err := cmd.CombinedOutput()
	if err != nil { t.Fatalf("browser test failed: %v\n%s", err, output) }
	t.Log(string(output))
}
