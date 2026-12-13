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
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
)

func TestPasskeyBrowser(t *testing.T) {
	config:=configuration.Get()
	oldURL,oldHTTPS:=config.ServerUrl,mfaHTTPS
	t.Cleanup(func(){config.ServerUrl=oldURL;mfaHTTPS=oldHTTPS})
	const username="passkey-browser-user"
	const password="passkey-browser-password"
	database.SaveUser(models.User{Name:username,Password:configuration.HashPassword(password,false,""),UserLevel:models.UserLevelUser},true)
	user,ok:=database.GetUserByName(username)
	if !ok {t.Fatal("missing browser test account")}
	t.Cleanup(func(){totp.RevokeAccess(user.Id);database.DeleteUser(user.Id)})
	static,err:=fs.Sub(staticFolderEmbedded,"web/static")
	if err!=nil {t.Fatal(err)}
	mux:=http.NewServeMux()
	mux.Handle("/",filesystemHandler(static))
	registerThemeRoutes(mux)
	mux.HandleFunc("/login",showLogin)
	mux.HandleFunc("/login/passkey/begin",beginPasskeyLogin)
	mux.HandleFunc("/login/passkey/finish",finishPasskeyLogin)
	mux.HandleFunc("/account/security",requireLogin(showAccountSecurity,true,false))
	mux.HandleFunc("/account/security/totp/setup",requireLogin(changeTotpSettings,true,false))
	mux.HandleFunc("/account/security/totp/confirm",requireLogin(changeTotpSettings,true,false))
	mux.HandleFunc("/account/security/passkey/register/begin",requireLogin(beginPasskeyRegistration,false,false))
	mux.HandleFunc("/account/security/passkey/register/finish",requireLogin(finishPasskeyRegistration,false,false))
	mux.HandleFunc("/account/security/passkey/rename",requireLogin(changePasskeys,false,false))
	mux.HandleFunc("/account/security/passkey/delete",requireLogin(changePasskeys,false,false))
	mux.HandleFunc("/logout",doLogout)
	mux.HandleFunc("/admin",requireLogin(func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte("Authenticated dashboard"))},true,false))
	server:=httptest.NewUnstartedServer(mux)
	origin:="https://localhost:"+strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)
	config.ServerUrl=origin+"/"
	mfaHTTPS=func()bool{return true}
	server.StartTLS()
	defer server.Close()
	cmd:=exec.Command("node","../../tests/passkey-browser.cjs",origin,username,password)
	output,err:=cmd.CombinedOutput()
	if err!=nil {t.Fatalf("browser test failed: %v\n%s",err,output)}
	t.Log(string(output))
	state,err:=database.GetTotp(user.Id)
	if err!=nil||len(state.Passkeys)!=0 {t.Fatal("browser did not revoke the passkey",err)}
}
