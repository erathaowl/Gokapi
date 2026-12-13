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
	"github.com/forceu/gokapi/internal/configuration/theme"
)

func TestThemeBrowser(t *testing.T) {
	store,err:=theme.Open(t.TempDir())
	if err!=nil {t.Fatal(err)}
	old:=themeStore.Swap(store)
	t.Cleanup(func(){themeStore.Store(old)})
	config:=configuration.Get()
	oldURL,oldHTTPS:=config.ServerUrl,mfaHTTPS
	t.Cleanup(func(){config.ServerUrl=oldURL;mfaHTTPS=oldHTTPS})
	static,err:=fs.Sub(staticFolderEmbedded,"web/static")
	if err!=nil {t.Fatal(err)}
	mux:=http.NewServeMux()
	mux.Handle("/",filesystemHandler(static))
	mux.HandleFunc("/login",showLogin)
	mux.HandleFunc("/admin",requireLogin(showAdminMenu,true,false))
	mux.HandleFunc("/appearance",requireLogin(showAppearance,true,false))
	mux.HandleFunc("/account/security",requireLogin(showAccountSecurity,true,false))
	mux.HandleFunc("/d",showDownload)
	registerThemeRoutes(mux)
	// Exercise prefix deployment: the reverse proxy strips /gokapi before forwarding.
	server:=httptest.NewUnstartedServer(http.StripPrefix("/gokapi",mux))
	origin:="https://localhost:"+strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)+"/gokapi"
	config.ServerUrl=origin+"/"
	mfaHTTPS=func()bool{return true}
	server.StartTLS()
	defer server.Close()
	cmd:=exec.Command("node","../../tests/theme-browser.cjs",origin)
	output,err:=cmd.CombinedOutput()
	if err!=nil {t.Fatalf("theme browser test failed: %v\n%s",err,output)}
	t.Log(string(output))
	if store.Current()!=theme.Default(){t.Fatal("reset did not restore default")}
}
