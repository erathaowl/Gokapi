//go:build !integration && test

package webserver

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/forceu/gokapi"
	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/storage/processingstatus"
	"github.com/forceu/gokapi/internal/test"
	"github.com/forceu/gokapi/internal/test/testconfiguration"
	"github.com/forceu/gokapi/internal/webserver/authentication"
	"github.com/forceu/gokapi/internal/webserver/authentication/csrftoken"
	"github.com/forceu/gokapi/internal/webserver/ratelimiter"
)

func TestMain(m *testing.M) {
	testconfiguration.Create(true)
	configuration.Load()
	configuration.ConnectDatabase()
	authentication.Init(configuration.Get().Authentication)
	go Start()
	time.Sleep(1 * time.Second)
	ratelimiter.SetUnitTestMode(true)
	exitVal := m.Run()
	testconfiguration.Delete()
	os.Exit(exitVal)
}

func TestEmbedFs(t *testing.T) {
	funcMap := template.FuncMap{
		"newAdminButtonContext": newAdminButtonContext,
		"forkVersion":           gokapi.ForkVersion,
		"currentTheme":          currentTheme,
		"customStaticSettings":  func() customStatic { return customStaticInfo },
	}
	templates, err := template.New("").Funcs(funcMap).ParseFS(templateFolderEmbedded, "web/templates/*.tmpl")
	if err != nil {
		t.Error("Unable to read templates")
		return
	}
	if !strings.Contains(templates.DefinedTemplates(), "header") {
		t.Error("Unable to parse templates")
	}
}

func TestAssetCacheVersion(t *testing.T) {
	templates, err := template.New("").ParseFS(templateFolderEmbedded, "web/templates/string_constants.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var upstream, version strings.Builder
	if err := templates.ExecuteTemplate(&upstream, "version", nil); err != nil {
		t.Fatal(err)
	}
	if err := templates.ExecuteTemplate(&version, "version_number", nil); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256([]byte(upstream.String()+":"+gokapi.ForkVersion())))[:10]
	if version.String() != want {
		t.Fatalf("asset cache version = %q, want %q; run go generate ./...", version.String(), want)
	}
	for _, asset := range []string{
		"css/min/gokapi.min." + want + ".css",
		"js/min/admin.min." + want + ".js",
		"js/min/all_public.min." + want + ".js",
		"js/min/end2end_admin.min." + want + ".js",
		"js/min/end2end_download.min." + want + ".js",
		"js/min/public_upload.min." + want + ".js",
	} {
		if _, err := staticFolderEmbedded.ReadFile("web/static/" + asset); err != nil {
			t.Error(err)
		}
	}
	for _, tc := range []struct{ file, script string }{
		{"html_login.tmpl", "passkey.js"},
		{"html_passkey.tmpl", "passkey.js"},
		{"html_download.tmpl", "file_preview.js"},
		{"html_appearance.tmpl", "appearance.js"},
	} {
		content, err := templateFolderEmbedded.ReadFile("web/templates/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(content), tc.script+`?v={{template "version_number"}}`) {
			t.Errorf("%s must use the shared asset cache version for %s", tc.file, tc.script)
		}
	}
}

func TestIndexRedirect(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/",
		RedirectUrl: configuration.Get().RedirectUrl,
		ResultCode:  http.StatusTemporaryRedirect,
	})
}

func TestIndexFile(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/index",
		RedirectUrl: configuration.Get().RedirectUrl,
		ResultCode:  http.StatusTemporaryRedirect,
	})
}

func TestIndexRedirectTarget(t *testing.T) {
	for _, tc := range []struct {
		name, serverURL, redirectURL, requestHost, want string
	}{
		{"empty", "https://files.example/", "", "", "login"},
		{"root", "https://files.example/", "/", "", "login"},
		{"relative root", "https://files.example/", "./", "", "login"},
		{"query only", "https://files.example/", "?home=true", "", "login"},
		{"fragment only", "https://files.example/", "#home", "", "login"},
		{"relative index", "https://files.example/", "./index", "", "login"},
		{"absolute index", "https://files.example/", "/index?source=home", "", "login"},
		{"static index", "https://files.example/", "index.html", "", "login"},
		{"same public URL", "https://files.example/", "https://files.example/", "", "login"},
		{"same host without slash", "https://files.example/", "https://files.example", "", "login"},
		{"same host default port", "https://files.example/", "https://FILES.example:443/index", "", "login"},
		{"same host HTTP", "https://files.example/", "http://files.example:80/", "", "login"},
		{"scheme relative", "https://files.example/", "//files.example/index", "", "login"},
		{"request alias", "https://files.example/", "https://alias.example/", "alias.example", "login"},
		{"different port", "https://files.example/", "https://files.example:8443/", "", "https://files.example:8443/"},
		{"external site", "https://files.example/", "https://example.org/", "", "https://example.org/"},
		{"local admin", "https://files.example/", "./admin", "", "./admin"},
		{"local login", "https://files.example/", "/login", "", "/login"},
		{"default login", "https://files.example/", "./login", "", "./login"},
		{"prefix root", "https://example.org/gokapi/", "/gokapi", "", "login"},
		{"prefix index", "https://example.org/gokapi/", "https://example.org/gokapi/index", "", "login"},
		{"prefix relative root", "https://example.org/gokapi/", ".", "", "login"},
		{"prefix external root", "https://example.org/gokapi/", "/", "", "/"},
		{"prefix local login", "https://example.org/gokapi/", "./login", "", "./login"},
		{"invalid scheme", "https://files.example/", "javascript:alert(1)", "", "login"},
		{"malformed URL", "https://files.example/", "https://%", "", "login"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := indexRedirectTarget(tc.serverURL, tc.redirectURL, tc.requestHost); got != tc.want {
				t.Errorf("redirect target: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIndexRedirectToLogin(t *testing.T) {
	config := configuration.Get()
	previous := config.RedirectUrl
	config.RedirectUrl = "./login"
	t.Cleanup(func() { config.RedirectUrl = previous })

	client := &http.Client{Timeout: 5 * time.Second}
	for _, endpoint := range []string{"/", "/index", "/index.html"} {
		t.Run(endpoint, func(t *testing.T) {
			response, err := client.Get("http://127.0.0.1:53843" + endpoint)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK || response.Request.URL.Path != "/login" {
				t.Errorf("landing URL ended at %s with status %d, want /login with status 200", response.Request.URL, response.StatusCode)
			}
		})
	}
}

func TestIndexRedirectLoop(t *testing.T) {
	// Use the same public URL as the redirect destination, reproducing the loop.
	config := configuration.Get()
	previous := config.RedirectUrl
	config.RedirectUrl = config.ServerUrl
	t.Cleanup(func() { config.RedirectUrl = previous })

	client := &http.Client{Timeout: 5 * time.Second}
	for _, endpoint := range []string{"/", "/index", "/index.html"} {
		t.Run(endpoint, func(t *testing.T) {
			response, err := client.Get("http://127.0.0.1:53843" + endpoint)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK || response.Request.URL.Path != "/login" {
				t.Errorf("landing URL ended at %s with status %d, want /login with status 200", response.Request.URL, response.StatusCode)
			}
		})
	}

	w := httptest.NewRecorder()
	showIndex(w, httptest.NewRequest(http.MethodHead, "/index", nil))
	if w.Code != http.StatusTemporaryRedirect || w.Header().Get("Location") != "login" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("expected an uncached redirect to login")
	}
}
func TestStaticDirs(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/css/cover.css",
		RequiredContent: []string{".btn-secondary:hover"},
	})
}

func postValues(username, password, csrf string) []test.PostBody {
	return []test.PostBody{
		{Key: "username", Value: username},
		{Key: "password", Value: password},
		{Key: "csrf-token", Value: csrf},
	}
}

func cookieValue(cookies []*http.Cookie, name string) string {
	for _, c := range cookies {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func generateCsrfToken(tokenType int) (*http.Request, string) {
	w := httptest.NewRecorder()
	token := csrftoken.Generate(w, tokenType)

	form := url.Values{"csrf_token": {token}}
	r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}
	return r, token
}

func generateCsrfCookieAndToken(tokenType int) ([]test.Cookie, string) {
	r, token := generateCsrfToken(tokenType)
	cookieValue, err := r.Cookie("gokapi_csrf")
	if err != nil {
		log.Fatal(err)
	}
	cookies := make([]test.Cookie, 0)
	cookies = append(cookies, test.Cookie{Name: cookieValue.Name, Value: cookieValue.Value})
	return cookies, token
}

func TestLogin(t *testing.T) {
	const loginUrl = "http://localhost:53843/login"

	// GET /login shows the login form
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             loginUrl,
		IsHtml:          true,
		ResultCode:      http.StatusOK,
		RequiredContent: []string{"id=\"uname_hidden\"", `href="https://github.com/erathaowl/Gokapi"`, "Gokapi </a>"},
		ExcludedContent: []string{"Gokapi v" + gokapi.ForkVersion(), `href="https://github.com/Forceu/Gokapi"`},
	})

	postConfig := test.HttpTestConfig{
		Url:             loginUrl,
		IsHtml:          true,
		Method:          "POST",
		ResultCode:      http.StatusOK,
		RequiredContent: []string{"id=\"uname_hidden\"", "Incorrect username or password"},
		ExcludedContent: []string{"URL=./admin"},
	}

	// POST with wrong username and password shows error
	cookies, token := generateCsrfCookieAndToken(csrftoken.TypeLogin)
	postConfig.PostValues = postValues("invalid", "invalid", token)
	postConfig.Cookies = cookies
	test.HttpPostRequest(t, postConfig)

	// POST with correct username but wrong password shows error
	cookies, token = generateCsrfCookieAndToken(csrftoken.TypeLogin)
	postConfig.PostValues = postValues("test", "invalid", token)
	postConfig.Cookies = cookies
	test.HttpPostRequest(t, postConfig)

	// POST with correct credentials but invalid CSRF token shows error
	postConfig.PostValues = postValues("test", "adminadmin", "invalid")
	postConfig.RequiredContent = []string{"id=\"uname_hidden\"", "The login session expired due to inactivity. Please try again."}
	test.HttpPostRequest(t, postConfig)

	// GET /login with OAuth2 enabled redirects to oauth-login
	oauthConfig := configuration.Get()
	oauthConfig.Authentication.Method = models.AuthenticationOAuth2
	oauthConfig.Authentication.OAuthProvider = "http://test.com"
	oauthConfig.Authentication.OAuthClientSecret = "secret"
	oauthConfig.Authentication.OAuthClientId = "client"
	authentication.Init(oauthConfig.Authentication)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         loginUrl,
		ResultCode:  http.StatusTemporaryRedirect,
		RedirectUrl: "oauth-login",
	})
	configuration.Get().Authentication.Method = models.AuthenticationInternal
	authentication.Init(configuration.Get().Authentication)

	// POST with valid credentials returns a redirect to admin and sets a session cookie
	cookies, token = generateCsrfCookieAndToken(csrftoken.TypeLogin)
	postConfig.RequiredContent = nil
	postConfig.ExcludedContent = nil
	postConfig.IsHtml = false
	postConfig.ResultCode = http.StatusTemporaryRedirect
	postConfig.RedirectUrl = "admin"
	postConfig.PostValues = postValues("test", "adminadmin", token)
	postConfig.Cookies = cookies
	cookiesPost := test.HttpPostRequest(t, postConfig)
	session := cookieValue(cookiesPost, "session_token")
	test.IsNotEqualString(t, session, "")

	// Visiting /login with a valid session redirects to admin
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         loginUrl,
		ResultCode:  http.StatusTemporaryRedirect,
		RedirectUrl: "admin",
		Cookies:     []test.Cookie{{Name: "session_token", Value: session}},
	})
}

func TestAdminNoAuth(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/admin",
		RedirectUrl: "login",
	})
}
func TestAdminAuth(t *testing.T) {
	t.Parallel()
	version, err := os.ReadFile("../../FORK_VERSION")
	if err != nil {
		t.Fatal(err)
	}
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/admin",
		RequiredContent: []string{"Downloads remaining", "Gokapi v" + strings.TrimSpace(string(version)) + "</a>", `href="https://github.com/erathaowl/Gokapi"`},
		ExcludedContent: []string{`href="https://github.com/Forceu/Gokapi"`},
		IsHtml:          true,
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "validsession",
		}},
	})
}
func TestAdminExpiredAuth(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/admin",
		RedirectUrl: "login",
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "expiredsession",
		}},
	})
}

func TestAdminRenewalAuth(t *testing.T) {
	t.Parallel()
	cookies := test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/admin",
		RequiredContent: []string{"Downloads remaining"},
		IsHtml:          true,
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "needsRenewal",
		}},
	})
	sessionCookie := "needsRenewal"
	for _, cookie := range cookies {
		if (*cookie).Name == "session_token" {
			sessionCookie = (*cookie).Value
			break
		}
	}
	if sessionCookie == "needsRenewal" {
		t.Error("Session not renewed")
	}
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/admin",
		RequiredContent: []string{"Downloads remaining"},
		IsHtml:          true,
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: sessionCookie,
		}},
	})
}

func TestAdminInvalidAuth(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/admin",
		RedirectUrl: "login",
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "invalid",
		}},
	})
}

func TestInvalidLink(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:                "http://localhost:53843/d?id=123",
		IgnoreRedirectParm: true,
		RedirectUrl:        "error",
	})
}

func TestError(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/error",
		RequiredContent: []string{"The link may have expired or the file has been downloaded too many times"},
		IsHtml:          true,
	})
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/error?e2e",
		RequiredContent: []string{"This file is encrypted, but no key was provided"},
		IsHtml:          true,
	})
}

func TestForgotPw(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/forgotpw",
		RequiredContent: []string{"--reconfigure"},
		IsHtml:          true,
	})
}

func TestLoginCorrect(t *testing.T) {
	t.Parallel()
	cookies, token := generateCsrfCookieAndToken(csrftoken.TypeLogin)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/login",
		RedirectUrl: "admin",
		Method:      "POST",
		Cookies:     cookies,
		PostValues:  []test.PostBody{{"username", "test"}, {"password", "adminadmin"}, {"csrf-token", token}},
	})
}

func TestLoginIncorrectPassword(t *testing.T) {
	t.Parallel()
	cookies, token := generateCsrfCookieAndToken(csrftoken.TypeLogin)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/login",
		RequiredContent: []string{"Incorrect username or password"},
		IsHtml:          true,
		Method:          "POST",
		Cookies:         cookies,
		PostValues:      []test.PostBody{{"username", "test"}, {"password", "incorrect"}, {"csrf-token", token}},
	})
	cookies, token = generateCsrfCookieAndToken(csrftoken.TypeLogin)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/login",
		RequiredContent: []string{"The login session expired due to inactivity. Please try again."},
		IsHtml:          true,
		Method:          "POST",
		Cookies:         cookies,
		PostValues:      []test.PostBody{{"username", "test"}, {"password", "incorrect"}, {"csrf-token", "incorrect"}},
	})
}
func TestLoginIncorrectUsername(t *testing.T) {
	t.Parallel()
	cookies, token := generateCsrfCookieAndToken(csrftoken.TypeLogin)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/login",
		RequiredContent: []string{"Incorrect username or password"},
		IsHtml:          true,
		Method:          "POST",
		Cookies:         cookies,
		PostValues:      []test.PostBody{{"username", "incorrect"}, {"password", "incorrect"}, {"csrf-token", token}},
	})
	cookies, token = generateCsrfCookieAndToken(csrftoken.TypeLogin)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/login",
		RequiredContent: []string{"The login session expired due to inactivity. Please try again."},
		IsHtml:          true,
		Method:          "POST",
		Cookies:         cookies,
		PostValues:      []test.PostBody{{"username", "incorrect"}, {"password", "incorrect"}, {"csrf-token", "incorrect"}},
	})
	cookies, token = generateCsrfCookieAndToken(csrftoken.TypeLogin)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/login",
		RequiredContent: []string{"The login session expired due to inactivity. Please try again."},
		IsHtml:          true,
		Method:          "POST",
		PostValues:      []test.PostBody{{"username", "incorrect"}, {"password", "incorrect"}, {"csrf-token", token}},
	})
}

func TestLogout(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/admin",
		RequiredContent: []string{"Downloads remaining"},
		IsHtml:          true,
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "logoutsession",
		}},
	})
	// Logout
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/logout",
		RedirectUrl: "login",
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "logoutsession",
		}},
	})
	// Admin after logout
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/admin",
		RedirectUrl: "login",
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "logoutsession",
		}},
	})
}

func TestDownloadHotlink(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/hotlink/PhSs6mFtf8O5YGlLMfNw9rYXx9XRNkzCnJZpQBi7inunv3Z4A.jpg",
		RequiredContent: []string{"123"},
	})
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/h/wjqlzpq2.jpg",
		RequiredContent: []string{"123"},
	})
	// Download expired hotlink
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/hotlink/PhSs6mFtf8O5YGlLMfNw9rYXx9XRNkzCnJZpQBi7inunv3Z4A.jpg",
		RequiredContent: []string{"The requested file has expired"},
	})
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/h/wjqlzpq2.jpg",
		RequiredContent: []string{"The requested file has expired"},
	})
}

func TestDownloadNoPassword(t *testing.T) {
	t.Parallel()
	// Show download page
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/d?id=Wzol7LyY2QVczXynJtVo",
		IsHtml:          true,
		RequiredContent: []string{"smallfile2"},
	})
	// Download
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/downloadFile?id=Wzol7LyY2QVczXynJtVo",
		RequiredContent: []string{"789"},
	})
	// Show download page expired file
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:                "http://127.0.0.1:53843/d?id=Wzol7LyY2QVczXynJtVo",
		IgnoreRedirectParm: true,
		RedirectUrl:        "error",
	})
	// Download expired file
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:                "http://127.0.0.1:53843/downloadFile?id=Wzol7LyY2QVczXynJtVo",
		IgnoreRedirectParm: true,
		RedirectUrl:        "error",
	})
}

func TestDownloadPagePassword(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/d?id=jpLXGJKigM4hjtA6T6sN",
		IsHtml:          true,
		RequiredContent: []string{"Password required"},
	})
}
func TestDownloadPageIncorrectPassword(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/d?id=jpLXGJKigM4hjtA6T6sN",
		IsHtml:          true,
		RequiredContent: []string{"Incorrect password!"},
		Method:          "POST",
		PostValues:      []test.PostBody{{"password", "incorrect"}},
	})
}

func TestDownloadIncorrectPasswordCookie(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/d?id=jpLXGJKigM4hjtA6T6sN",
		IsHtml:          true,
		RequiredContent: []string{"Password required"},
		Cookies:         []test.Cookie{{"pjpLXGJKigM4hjtA6T6sN", "invalid"}},
	})
}

func TestDownloadIncorrectPassword(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://127.0.0.1:53843/downloadFile?id=jpLXGJKigM4hjtA6T6sN",
		RedirectUrl: "d?id=jpLXGJKigM4hjtA6T6sN",
		Cookies:     []test.Cookie{{"pjpLXGJKigM4hjtA6T6sN", "invalid"}},
	})
}

func TestDownloadCorrectPassword(t *testing.T) {
	t.Parallel()
	// Submit download page correct password
	cookies := test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://127.0.0.1:53843/d?id=jpLXGJKigM4hjtA6T6sN2",
		RedirectUrl: "d?id=jpLXGJKigM4hjtA6T6sN2",
		Method:      "POST",
		PostValues:  []test.PostBody{{"password", "123"}},
	})
	pwCookie := ""
	for _, cookie := range cookies {
		if (*cookie).Name == "pjpLXGJKigM4hjtA6T6sN2" {
			pwCookie = (*cookie).Value
			break
		}
	}
	if pwCookie == "" {
		t.Error("Cookie not set")
	}
	// Show download page correct password
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/d?id=jpLXGJKigM4hjtA6T6sN2",
		IsHtml:          true,
		RequiredContent: []string{"smallfile"},
		Cookies:         []test.Cookie{{"pjpLXGJKigM4hjtA6T6sN2", pwCookie}},
	})
	// Download correct password
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/downloadFile?id=jpLXGJKigM4hjtA6T6sN2",
		RequiredContent: []string{"456"},
		Cookies:         []test.Cookie{{"pjpLXGJKigM4hjtA6T6sN2", pwCookie}},
	})
}

func TestPostUploadNoAuth(t *testing.T) {
	t.Parallel()
	test.HttpPostUploadRequest(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/uploadChunk",
		UploadFileName:  "test/fileupload.jpg",
		ResultCode:      http.StatusUnauthorized,
		UploadFieldName: "file",

		RequiredContent: []string{"{\"Result\":\"error\",\"ErrorMessage\":\"Not authenticated\"}"},
	})
}

func TestPostUpload(t *testing.T) {
	// Open the SSE connection
	req, err := http.NewRequest("GET", "http://127.0.0.1:53843/uploadStatus", nil)
	test.IsNil(t, err)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cookie", "session_token=validsession")

	resp, err := http.DefaultClient.Do(req)
	test.IsNil(t, err)
	defer resp.Body.Close()

	test.IsEqualInt(t, resp.StatusCode, http.StatusOK)
	scanner := bufio.NewScanner(resp.Body)

	test.HttpPostUploadRequest(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/uploadChunk",
		UploadFileName:  "test/fileupload.jpg",
		UploadFieldName: "file",
		PostValues: []test.PostBody{{
			Key:   "dztotalfilesize",
			Value: "50",
		}, {
			Key:   "dzchunkbyteoffset",
			Value: "0",
		}, {
			Key:   "dzuuid",
			Value: "eeng4ier3Taen7a",
		}},
		RequiredContent: []string{"{\"result\":\"OK\"}"},
		ExcludedContent: []string{"\"Id\":\"\"", "HotlinkId\":\"\"", "ErrorMessage"},
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "validsession",
		}},
	})
	go func() {
		time.Sleep(200 * time.Millisecond)
		test.HttpPostRequest(t, test.HttpTestConfig{
			Url: "http://127.0.0.1:53843/api/chunk/complete",
			Headers: []test.Header{
				{"apikey", "validkeyid7"},
				{"uuid", "eeng4ier3Taen7a"},
				{"filename", "fileupload.jpg"},
				{"filecontenttype", "test-content"},
				{"filesize", "50"},
				{"nonblocking", "true"},
			},
			RequiredContent: []string{"{\"result\":\"OK\"}"},
			Cookies: []test.Cookie{{
				Name:  "session_token",
				Value: "validsession",
			}},
		})
	}()

	var receivedStatus eventUploadStatus
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data:") {
			message := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			t.Log(message)
			err = json.Unmarshal([]byte(message), &receivedStatus)
			test.IsNil(t, err)
			if receivedStatus.UploadStatus == processingstatus.StatusFinished {
				break
			}
		}
	}
	test.IsEqualInt(t, receivedStatus.UploadStatus, processingstatus.StatusFinished)
	test.IsNotEmpty(t, receivedStatus.FileId)
	err = scanner.Err()
	test.IsNil(t, err)
	file, ok := database.GetMetaDataById(receivedStatus.FileId)
	test.IsEqualBool(t, ok, true)
	test.IsEqualString(t, file.Name, "fileupload.jpg")
}

// Originally declared in Sse, but should not be public
type eventUploadStatus struct {
	Event        string `json:"event"`
	ChunkId      string `json:"chunk_id"`
	FileId       string `json:"file_id"`
	ErrorMessage string `json:"error_message"`
	UploadStatus int    `json:"upload_status"`
}

func TestApiPageAuthorized(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/apiKeys",
		IsHtml:          true,
		RequiredContent: []string{"Click on the API key name to give it a new name."},
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "validsession",
		}},
	})
}
func TestApiPageNotAuthorized(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/apiKeys",
		RedirectUrl:     "login",
		ResultCode:      http.StatusTemporaryRedirect,
		ExcludedContent: []string{"Click on the API key name to give it a new name."},
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "invalid",
		}},
	})
}

func TestProcessApi(t *testing.T) {
	// Not authorised
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/api/files/list",
		RequiredContent: []string{`{"Result":"error","ErrorMessage":"Unauthorized","ErrorCode":2}`},
		ExcludedContent: []string{"smallfile2"},
		ResultCode:      401,
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "invalid",
		}},
	})
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/api/files/list",
		RequiredContent: []string{`{"Result":"error","ErrorMessage":"Unauthorized","ErrorCode":2}`},
		ExcludedContent: []string{"smallfile2"},
		ResultCode:      401,
		Headers:         []test.Header{{"apikey", "invalid"}},
	})

	// Valid session does not grant API access
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/api/files/list",
		RequiredContent: []string{`{"Result":"error","ErrorMessage":"Unauthorized","ErrorCode":2}`},
		ExcludedContent: []string{"smallfile2"},
		ResultCode:      401,
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "validsession",
		}},
	})
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://127.0.0.1:53843/api/files/list",
		RequiredContent: []string{"smallfile2"},
		ExcludedContent: []string{"Unauthorized"},
		Headers:         []test.Header{{"apikey", "validkey"}},
	})
}

func TestDisableLogin(t *testing.T) {
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:         "http://localhost:53843/admin",
		RedirectUrl: "login",
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "invalid",
		}},
	})
	configuration.Get().Authentication.Method = models.AuthenticationDisabled
	authentication.Init(configuration.Get().Authentication)
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:             "http://localhost:53843/admin",
		RequiredContent: []string{"Downloads remaining"},
		IsHtml:          true,
		Cookies: []test.Cookie{{
			Name:  "session_token",
			Value: "invalid",
		}},
	})
	configuration.Get().Authentication.Method = models.AuthenticationInternal
	authentication.Init(configuration.Get().Authentication)
}

func TestResponseError(t *testing.T) {
	w, _ := test.GetRecorder("GET", "/", nil, nil, nil)
	responseError(w, errors.New("testerror"))
	test.IsEqualInt(t, w.Result().StatusCode, 400)
	test.ResponseBodyContains(t, w, "testerror")
}

func TestServeWasmDownloader(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:    "http://localhost:53843/main.wasm",
		IsHtml: false,
	})
}
func TestServeWasmE2E(t *testing.T) {
	t.Parallel()
	test.HttpPageResult(t, test.HttpTestConfig{
		Url:    "http://localhost:53843/e2e.wasm",
		IsHtml: false,
	})
}

func TestConvertGlobalConfigFileRequestLimits(t *testing.T) {
	env := configuration.GetEnvironment()
	// Non-admin user without any file requests must still receive the server limits
	user := models.User{Id: 9999, UserLevel: models.UserLevelUser}
	view := (&AdminView{}).convertGlobalConfig(ViewFileRequests, user)
	test.IsEqualInt(t, len(view.FileRequests), 0)
	test.IsEqualInt(t, view.FileRequestMaxFiles, env.MaxFilesGuestUpload)
	test.IsEqualInt(t, view.FileRequestMaxSize, env.MaxSizeGuestUploadMb)
	test.IsEqualBool(t, view.FileRequestMaxFiles > 0, true)
	test.IsEqualBool(t, view.FileRequestMaxSize > 0, true)

	user.UserLevel = models.UserLevelAdmin
	view = (&AdminView{}).convertGlobalConfig(ViewFileRequests, user)
	test.IsEqualInt(t, view.FileRequestMaxFiles, 0)
	test.IsEqualInt(t, view.FileRequestMaxSize, 0)
}
