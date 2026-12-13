//go:build test && !integration

package webserver

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/configuration/theme"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/authentication"
)

func TestThemeEndpoints(t *testing.T) {
	store,err := theme.Open(t.TempDir())
	if err != nil { t.Fatal(err) }
	old := themeStore.Swap(store)
	t.Cleanup(func(){themeStore.Store(old)})
	admin,ok := database.GetSuperAdmin()
	if !ok { t.Fatal("missing super admin") }
	mux := http.NewServeMux()
	registerThemeRoutes(mux)
	mux.HandleFunc("/appearance",requireLogin(showAppearance,true,false))

	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w,httptest.NewRequest(http.MethodGet,path,nil))
		return w
	}
	if w := get("/appearance"); w.Code != http.StatusTemporaryRedirect { t.Fatal("unauthenticated",w.Code) }
	for _, rank := range []models.UserRank{models.UserLevelUser,models.UserLevelAdmin} {
		for _, method := range []string{http.MethodGet,http.MethodPost} {
			r := authentication.SetUserInRequest(httptest.NewRequest(method,"/appearance",nil),models.User{UserLevel:rank})
			w := httptest.NewRecorder()
			showAppearance(w,r)
			if w.Code != http.StatusForbidden { t.Fatal("unauthorized",w.Code) }
		}
	}
	mode := configuration.Get().Authentication.Method
	configuration.Get().Authentication.Method = models.AuthenticationDisabled
	w := httptest.NewRecorder()
	showAppearance(w,authentication.SetUserInRequest(httptest.NewRequest(http.MethodGet,"/appearance",nil),admin))
	configuration.Get().Authentication.Method = mode
	if w.Code != http.StatusForbidden { t.Fatal("disabled authentication",w.Code) }

	tokenPattern := regexp.MustCompile(`name="csrf-token" value="([^"]+)"`)
	post := func(action, imageID string, data []byte, validToken bool, color string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		showAppearance(w,authentication.SetUserInRequest(httptest.NewRequest(http.MethodGet,"/appearance",nil),admin))
		if w.Code != 200 { t.Fatalf("editor: %d %s",w.Code,w.Body.String()) }
		match := tokenPattern.FindStringSubmatch(w.Body.String())
		if len(match)!=2 { t.Fatal("missing CSRF token",w.Body.String()) }
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		token := "invalid"
		if validToken { token = match[1] }
		for k,v := range map[string]string{
			"csrf-token":token,"action":action,"preset":"forest","background":color,
			"surface":"#203b2d","accent":"#4ade80","background-image":imageID,
			"size":"cover","position":"center","overlay":"20",
		} { if err := writer.WriteField(k,v);err!=nil {t.Fatal(err)} }
		if data != nil {
			f,err := writer.CreateFormFile("image","background.png")
			if err!=nil {t.Fatal(err)}
			if _,err := f.Write(data);err!=nil {t.Fatal(err)}
		}
		if err:=writer.Close();err!=nil {t.Fatal(err)}
		r := httptest.NewRequest(http.MethodPost,"/appearance",&body)
		r.Header.Set("Content-Type",writer.FormDataContentType())
		for _, c := range w.Result().Cookies() {r.AddCookie(c)}
		w = httptest.NewRecorder()
		showAppearance(w,authentication.SetUserInRequest(r,admin))
		return w
	}
	if w:=post("save","forest",nil,false,"#14251d");w.Code!=400 || currentTheme()!=theme.Default(){t.Fatal("CSRF",w.Code)}
	if w:=post("save","forest",nil,true,"#ffffff");w.Code!=400 || currentTheme()!=theme.Default(){t.Fatal("contrast",w.Code)}
	if w:=post("save","upload",[]byte("<svg/>"),true,"#14251d");w.Code!=400 || currentTheme()!=theme.Default(){t.Fatal("invalid image",w.Code)}
	if w:=post("save","forest",nil,true,"#14251d");w.Code!=303 || w.Header().Get("Location")!="./appearance?saved=1"{t.Fatal("save",w.Code,w.Body.String())}
	css:=get("/theme.css")
	if css.Code!=200 || !strings.Contains(css.Header().Get("Cache-Control"),"no-store") || !strings.Contains(css.Body.String(),"--gokapi-background: #14251d") {t.Fatal("theme CSS",css.Code)}
	for _, p:=range theme.Presets(){
		if w:=get("/theme/background/"+p.Preset);w.Code!=200 || !strings.HasPrefix(w.Header().Get("Content-Type"),"image/"){t.Fatal(p.Preset,w.Code)}
	}
	var image bytes.Buffer
	if err:=png.Encode(&image,imagepkg());err!=nil {t.Fatal(err)}
	if w:=post("save","upload",image.Bytes(),true,"#14251d");w.Code!=303{t.Fatal("upload",w.Code,w.Body.String())}
	id:=currentTheme().BackgroundImage
	if !theme.IsCustomImage(id){t.Fatal(id)}
	if w:=get("/theme/background/"+id);w.Code!=200||w.Header().Get("Content-Type")!="image/jpeg"||!strings.Contains(w.Header().Get("Cache-Control"),"immutable"){t.Fatal("custom image",w.Code)}
	if w:=get("/theme/background/config.json");w.Code!=404{t.Fatal("arbitrary file",w.Code)}
	if w:=post("reset","none",nil,true,"#14251d");w.Code!=303 || currentTheme()!=theme.Default(){t.Fatal("reset",w.Code)}
	if w:=get("/theme/background/"+id);w.Code!=404{t.Fatal("old background still served",w.Code)}
}

func imagepkg() image.Image {
	return image.NewRGBA(image.Rect(0,0,2,2))
}
