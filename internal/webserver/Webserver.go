package webserver

/**
Handling of webserver and requests / uploads
*/

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	templatetext "text/template"
	"time"

	"github.com/NYTimes/gziphandler"
	"github.com/forceu/gokapi"
	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/encryption"
	"github.com/forceu/gokapi/internal/environment"
	"github.com/forceu/gokapi/internal/helper"
	"github.com/forceu/gokapi/internal/logging"
	"github.com/forceu/gokapi/internal/logging/serverstats"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/storage"
	"github.com/forceu/gokapi/internal/storage/filerequest"
	"github.com/forceu/gokapi/internal/storage/presign"
	"github.com/forceu/gokapi/internal/webserver/api"
	"github.com/forceu/gokapi/internal/webserver/api/mutex/apimutex"
	"github.com/forceu/gokapi/internal/webserver/authentication"
	"github.com/forceu/gokapi/internal/webserver/authentication/csrftoken"
	"github.com/forceu/gokapi/internal/webserver/authentication/downloadPasswordToken"
	"github.com/forceu/gokapi/internal/webserver/authentication/oauth"
	"github.com/forceu/gokapi/internal/webserver/authentication/sessionmanager"
	"github.com/forceu/gokapi/internal/webserver/authentication/tokengeneration"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
	"github.com/forceu/gokapi/internal/webserver/errorHandling"
	"github.com/forceu/gokapi/internal/webserver/favicon"
	"github.com/forceu/gokapi/internal/webserver/fileupload"
	"github.com/forceu/gokapi/internal/webserver/ratelimiter"
	"github.com/forceu/gokapi/internal/webserver/sse"
	"github.com/forceu/gokapi/internal/webserver/ssl"
)

// TODO add 404 handler

// staticFolderEmbedded is the embedded version of the "static" folder
// This contains JS files, CSS, images etc
//
//go:embed web/static
var staticFolderEmbedded embed.FS

// templateFolderEmbedded is the embedded version of the "templates" folder
// This contains templates that Gokapi uses for creating the HTML output
//
//go:embed web/templates
var templateFolderEmbedded embed.FS

// wasmDownloadFile is the compiled binary of the wasm downloader
// Will be generated with go generate ./...
//
//go:embed web/main.wasm
var wasmDownloadFile embed.FS

// wasmE2EFile is the compiled binary of the wasm e2e encrypter
// Will be generated with go generate ./...
//
//go:embed web/e2e.wasm
var wasmE2EFile embed.FS

const timeOutWebserverRead = 2 * time.Hour
const timeOutWebserverWrite = 12 * time.Hour

// templateFolder contains all parsed templates
var templateFolder *template.Template

// customStaticInfo is passed to all templates, so custom CSS or JS can be embedded
var customStaticInfo customStatic

// imageExpiredPicture is sent for an expired hotlink
var imageExpiredPicture []byte

// srv is the web server that is used for this module
var srv http.Server

// Start the webserver on the port set in the config
func Start() {
	loadTheme()
	initTemplates(templateFolderEmbedded)
	webserverDir, _ := fs.Sub(staticFolderEmbedded, "web/static")
	var err error

	mux := http.NewServeMux()
	loadCustomCssJsInfo(webserverDir)
	loadExpiryImage()

	mux.Handle("/", filesystemHandler(webserverDir))
	mux.HandleFunc("/{$}", showIndex)
	mux.HandleFunc("/auth/token", requireLogin(handleGenerateAuthToken, false, false))
	mux.HandleFunc("/admin", requireLogin(showAdminMenu, true, false))
	mux.HandleFunc("/appearance", requireLogin(showAppearance, true, false))
	mux.HandleFunc("/api/", processApi)
	mux.HandleFunc("/apiKeys", requireLogin(showApiAdmin, true, false))
	mux.HandleFunc("/changePassword", requireLogin(changePassword, true, true))
	mux.HandleFunc("/d", showDownload)
	mux.HandleFunc("/downloadFile", downloadFile)
	mux.HandleFunc("/downloadPresigned", requireLogin(downloadPresigned, false, false))
	mux.HandleFunc("/e2eSetup", requireLogin(showE2ESetup, true, false))
	mux.HandleFunc("/error", showError)
	mux.HandleFunc("/filerequests", requireLogin(showUploadRequest, true, false))
	mux.HandleFunc("/forgotpw", forgotPassword)
	mux.HandleFunc("/h/", showHotlink)
	mux.HandleFunc("/hotlink/", showHotlink) // backward compatibility
	mux.HandleFunc("/index", showIndex)
	mux.HandleFunc("/login", showLogin)
	mux.HandleFunc("/login/totp", showTotpLogin)
	mux.HandleFunc("/login/passkey/begin", beginPasskeyLogin)
	mux.HandleFunc("/login/passkey/finish", finishPasskeyLogin)
	mux.HandleFunc("/account/security/passkey/register/begin", requireLogin(beginPasskeyRegistration, false, false))
	mux.HandleFunc("/account/security/passkey/register/finish", requireLogin(finishPasskeyRegistration, false, false))
	mux.HandleFunc("/account/security/passkey/rename", requireLogin(changePasskeys, false, false))
	mux.HandleFunc("/account/security/passkey/delete", requireLogin(changePasskeys, false, false))
	mux.HandleFunc("/account/security/passkey/reset", requireLogin(changePasskeys, false, false))
	mux.HandleFunc("/account/security", requireLogin(showAccountSecurity, true, false))
	mux.HandleFunc("/account/security/totp/setup", requireLogin(changeTotpSettings, true, false))
	mux.HandleFunc("/account/security/totp/confirm", requireLogin(changeTotpSettings, true, false))
	mux.HandleFunc("/account/security/totp/disable", requireLogin(changeTotpSettings, true, false))
	mux.HandleFunc("/account/security/totp/recovery/regenerate", requireLogin(changeTotpSettings, true, false))
	mux.HandleFunc("/account/security/totp/reset", requireLogin(changeTotpSettings, true, false))
	mux.HandleFunc("/logs", requireLogin(showLogs, true, false))
	mux.HandleFunc("/logout", doLogout)
	mux.HandleFunc("/logout_auto", doLogoutAuto)
	mux.HandleFunc("/publicUpload", showPublicUpload)
	mux.HandleFunc("/uploadChunk", requireLogin(uploadChunk, false, false))
	mux.HandleFunc("/uploadStatus", requireLogin(sse.GetStatusSSE, false, false))
	mux.HandleFunc("/users", requireLogin(showUserAdmin, true, false))
	mux.Handle("/main.wasm", gziphandler.GzipHandler(http.HandlerFunc(serveDownloadWasm)))
	mux.Handle("/e2e.wasm", gziphandler.GzipHandler(http.HandlerFunc(serveE2EWasm)))
	mux.HandleFunc("/d/{id}/{filename}", redirectFromFilename)
	mux.HandleFunc("/dh/{id}/{filename}", downloadFileWithNameInUrl)

	addMuxForCustomContent(mux)
	registerThemeRoutes(mux)

	if configuration.Get().Authentication.Method == models.AuthenticationOAuth2 {
		oauth.Init(configuration.Get().ServerUrl, configuration.Get().Authentication)
		mux.HandleFunc("/oauth-login", oauth.HandlerLogin)
		mux.HandleFunc("/oauth-callback", oauth.HandlerCallback)
		mux.HandleFunc("/oauth-logout", oauth.HandlerLogout)
	}

	fmt.Println("Binding webserver to " + configuration.Get().Port)
	srv = http.Server{
		Addr:         configuration.Get().Port,
		ReadTimeout:  timeOutWebserverRead,
		WriteTimeout: timeOutWebserverWrite,
		Handler:      mux,
	}
	infoMessage := "Webserver can be accessed at " + configuration.Get().ServerUrl + "admin\nPress CTRL+C to stop Gokapi"
	if strings.Contains(configuration.Get().ServerUrl, "127.0.0.1") {
		if configuration.Get().UseSsl {
			infoMessage = strings.Replace(infoMessage, "http://", "https://", 1)
		} else {
			infoMessage = strings.Replace(infoMessage, "https://", "http://", 1)
		}
	}
	if configuration.Get().UseSsl {
		ssl.GenerateIfInvalidCert(configuration.Get().ServerUrl, false)
		fmt.Println(infoMessage)
		err = srv.ListenAndServeTLS(ssl.GetCertificateLocations())
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	} else {
		fmt.Println(infoMessage)
		err = srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}
}

func filesystemHandler(webserverDir fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/favicon") {
			handleFavicon(w, r)
			return
		}
		addCacheHeader(w)
		http.FileServer(http.FS(webserverDir)).ServeHTTP(w, r)
	}
}

func handleFavicon(w http.ResponseWriter, r *http.Request) {
	icon := favicon.GetFavicon(r.URL.Path)
	_, _ = w.Write(icon)
}

func loadExpiryImage() {
	svgTemplate, err := templatetext.ParseFS(templateFolderEmbedded, "web/templates/expired_file_svg.tmpl")
	helper.Check(err)
	var buf bytes.Buffer
	err = svgTemplate.Execute(&buf, struct {
		PublicName string
	}{PublicName: configuration.Get().PublicName})
	helper.Check(err)
	imageExpiredPicture = buf.Bytes()
}

// Shutdown closes the webserver gracefully
func Shutdown() {
	sse.Shutdown()
	err := srv.Shutdown(context.Background())
	if err != nil {
		log.Println(err)
	}
}

// Initialises the templateFolder variable by scanning through all the templates.
// If a folder "templates" exists in the main directory, it is used.
// Otherwise, templateFolderEmbedded will be used.
func initTemplates(templateFolderEmbedded embed.FS) {
	var err error

	funcMap := template.FuncMap{
		"newAdminButtonContext": newAdminButtonContext,
		"forkVersion":           gokapi.ForkVersion,
		"currentTheme":          currentTheme,
		"customStaticSettings":  func() customStatic { return customStaticInfo },
	}
	if helper.FolderExists("templates") {
		fmt.Println("Found folder 'templates', using local folder instead of internal template folder")
		templateFolder, err = template.New("").Funcs(funcMap).ParseGlob("templates/*.tmpl")
		helper.Check(err)
	} else {
		templateFolder, err = template.New("").Funcs(funcMap).ParseFS(templateFolderEmbedded, "web/templates/*.tmpl")
		helper.Check(err)
	}
}

// Sends a redirect HTTP output to the client. Variable url is used to redirect to ./url
func redirect(w http.ResponseWriter, r *http.Request, url string) {
	helper.RedirectRelative(w, url)
}

type redirectValues struct {
	FileId           string
	RedirectUrl      string
	Name             string
	Size             string
	PublicName       string
	BaseUrl          string
	PasswordRequired bool
}

// Handling of /id/?/? - used when filename shall be displayed, will redirect to the regular download URL
func redirectFromFilename(w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	id := r.PathValue("id")
	file, ok := storage.GetFile(id)
	if !ok {
		redirect(w, r, "../../error")
		return
	}

	config := configuration.Get()
	err := templateFolder.ExecuteTemplate(w, "redirect_filename", redirectValues{
		FileId:           id,
		RedirectUrl:      "d",
		Name:             file.Name,
		Size:             file.Size,
		PublicName:       config.PublicName,
		BaseUrl:          config.ServerUrl,
		PasswordRequired: file.PasswordHash != ""})
	helper.CheckIgnoreTimeout(err)
}

// Handling of /main.wasm
func serveDownloadWasm(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Cache-Control", "public, max-age=100800") // 2 days
	w.Header().Set("Content-Type", "application/wasm")
	file, err := wasmDownloadFile.ReadFile("web/main.wasm")
	helper.Check(err)
	_, _ = w.Write(file)
}

// Handling of /e2e.wasm
func serveE2EWasm(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Cache-Control", "public, max-age=100800") // 2 days
	w.Header().Set("Content-Type", "application/wasm")
	file, err := wasmE2EFile.ReadFile("web/e2e.wasm")
	helper.Check(err)
	_, _ = w.Write(file)
}

// Handling of /logout
func doLogout(w http.ResponseWriter, r *http.Request) {
	clearTotpPending(w, r)
	clearPasskeyPending(w, r)
	authentication.Logout(w, r)
}

// Handling of /logout_auto
// Displayed when another tab logs out
func doLogoutAuto(w http.ResponseWriter, r *http.Request) {
	err := templateFolder.ExecuteTemplate(w, "logout", genericView{RedirectUrl: configuration.Get().RedirectUrl,
		PublicName:    configuration.Get().PublicName,
		CustomContent: customStaticInfo})
	helper.CheckIgnoreTimeout(err)
}

// Handle both landing URLs without redirecting between them.
func showIndex(w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	w.Header().Set("X-Robots-Tag", "noindex")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	config := configuration.Get()
	redirect(w, r, indexRedirectTarget(config.ServerUrl, config.RedirectUrl, r.Host))
}

// Fall back to the regular login flow when the configured landing URL would
// redirect back to Gokapi's root, index or legacy static index.
func indexRedirectTarget(serverURL, redirectURL, requestHost string) string {
	target, err := url.Parse(strings.TrimSpace(redirectURL))
	if err != nil || target.String() == "" || target.Opaque != "" || target.User != nil {
		return "login"
	}
	base, err := url.Parse(serverURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return "login"
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/"
	base.RawPath = ""
	base.RawQuery = ""
	base.Fragment = ""
	resolved := base.ResolveReference(target)
	if resolved.Host == "" || (resolved.Scheme != "http" && resolved.Scheme != "https") {
		return "login"
	}

	// Ignore default ports and host-name casing, including HTTP-to-HTTPS redirects.
	hostKey := func(u *url.URL) string {
		port := u.Port()
		if port == "" || (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
			return strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		}
		return strings.ToLower(u.Host)
	}
	requestURL := &url.URL{Scheme: base.Scheme, Host: requestHost}
	root := path.Clean(base.Path)
	destination := path.Clean("/" + strings.TrimPrefix(resolved.Path, "/"))
	if hostKey(resolved) == hostKey(base) || hostKey(resolved) == hostKey(requestURL) {
		if destination == root || destination == path.Join(root, "index") || destination == path.Join(root, "index.html") {
			return "login"
		}
	}
	return target.String()
}

func handleGenerateAuthToken(w http.ResponseWriter, r *http.Request) {
	user, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}
	if configuration.Get().Authentication.Method == models.AuthenticationInternal {
		id := strconv.Itoa(user.Id)
		apimutex.Lock(apimutex.TypeUser, id)
		defer apimutex.Unlock(apimutex.TypeUser, id)
		current, exists := database.GetUser(user.Id)
		if !exists || current.ResetPassword || current.Password != user.Password || !sessionmanager.GenerationMatches(r, user.Id) {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		user = current
	}
	if expected := r.Header.Get("X-Gokapi-User"); expected != "" && expected != strconv.Itoa(user.Id) {
		http.Error(w, "Account changed; reload the page", http.StatusForbidden)
		return
	}
	permString := r.Header.Get("permission")
	var permission models.ApiPermission
	for _, perm := range strings.Split(permString, ",") {
		perm = strings.TrimSpace(perm)
		if perm == "" {
			continue
		}
		parsedPerm, errParsing := models.ApiPermissionFromString(perm)
		if errParsing != nil {
			http.Error(w, "Invalid permission", http.StatusBadRequest)
			return
		}
		permission = permission | parsedPerm
	}
	token, expiry, err := tokengeneration.Generate(user, permission)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	_, _ = w.Write([]byte("{\"key\":\"" + token + "\",\"expiry\":" + strconv.FormatInt(expiry, 10) + "}"))
}

// Handling of /changePassword
func changePassword(w http.ResponseWriter, r *http.Request) {
	var errMessage string
	user, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}
	id := strconv.Itoa(user.Id)
	apimutex.Lock(apimutex.TypeUser, id)
	defer apimutex.Unlock(apimutex.TypeUser, id)
	user, exists := database.GetUser(user.Id)
	if !exists || !sessionmanager.GenerationMatches(r, user.Id) {
		redirect(w, r, "login")
		return
	}
	if !user.ResetPassword {
		redirect(w, r, "admin")
		return
	}
	err = r.ParseForm()
	if err != nil {
		fmt.Println("Invalid form data sent to server for /changePassword")
		fmt.Println(err)
		errMessage = "Invalid form data sent"
	} else {
		var ok bool
		var pwHash string

		pw := r.PostForm.Get("newpw")
		csrf := r.PostForm.Get("csrf-token")
		pwHash, ok, err = validateNewPassword(r, pw, user, csrf)
		if err != nil {
			errMessage = firstLetterUpper(err.Error())
		}
		if ok {
			user.Password = pwHash
			user.ResetPassword = false
			state, err := database.GetTotp(user.Id)
			if err != nil {
				mfaError(w, err)
				return
			}
			next, err := totp.ChangeSecurityState(user.Id, state, state)
			if err != nil {
				mfaError(w, err)
				return
			}
			database.SaveUser(user, false)
			clearTotpPending(w, r)
			clearPasskeyPending(w, r)
			sessionmanager.CreateSessionForGeneration(w, user.Id, next.Generation)
			redirect(w, r, "admin")
			return
		}
	}
	config := configuration.Get()
	err = templateFolder.ExecuteTemplate(w, "changepw",
		genericView{PublicName: config.PublicName,
			MinPasswordLength: configuration.GetEnvironment().MinLengthPassword,
			ErrorMessage:      errMessage,
			CustomContent:     customStaticInfo,
			CsrfToken:         csrftoken.Generate(w, csrftoken.TypeLogin)})
	helper.CheckIgnoreTimeout(err)
}

// validateNewPassword validates the new password and returns the new password hash if the password is valid.
// If the password is not valid, it returns an error message and an empty string.
// If the password is valid, it returns the hash as a string and true.
func validateNewPassword(r *http.Request, newPassword string, user models.User, userCsrfToken string) (string, bool, error) {
	if len(newPassword) == 0 {
		return user.Password, false, nil
	}
	if !csrftoken.IsValid(r, csrftoken.TypeLogin, userCsrfToken) {
		return "", false, errors.New("form was not submitted completely")
	}
	if len(newPassword) < configuration.GetEnvironment().MinLengthPassword {
		return "", false, errors.New("password is too short")
	}
	isSame, _ := configuration.VerifyPassword(newPassword, user.Password, "")
	if isSame {
		return "", false, errors.New("new password has to be different from the old password")
	}
	newPasswordHash := configuration.HashPassword(newPassword, false, "")
	return newPasswordHash, true, nil
}

func firstLetterUpper(s string) string {
	if len(s) == 0 {
		return s
	}
	return strings.ToUpper(string(s[0])) + s[1:]
}

// Handling of /error
func showError(w http.ResponseWriter, r *http.Request) {

	displayedError := errorHandling.Get(r)

	if r.URL.Query().Has("e2e") {
		displayedError.ErrorId = errorHandling.TypeE2ECipher
		displayedError.IsGeneric = true
		displayedError.CardWidth = "25rem"
	}

	err := templateFolder.ExecuteTemplate(w, "error", genericView{
		ErrorId:           displayedError.ErrorId,
		ErrorCardWidth:    displayedError.CardWidth,
		IsGenericError:    displayedError.IsGeneric,
		ErrorTitle:        displayedError.Title,
		ErrorMessage:      displayedError.Message,
		ErrorOauthMessage: displayedError.OAuthProviderMessage,
		PublicName:        configuration.Get().PublicName,
		CustomContent:     customStaticInfo})
	helper.CheckIgnoreTimeout(err)
}

// Handling of /forgotpw
func forgotPassword(w http.ResponseWriter, r *http.Request) {
	err := templateFolder.ExecuteTemplate(w, "forgotpw", genericView{
		PublicName:    configuration.Get().PublicName,
		CustomContent: customStaticInfo})
	helper.CheckIgnoreTimeout(err)
}

// Handling of /filerequest
func showUploadRequest(w http.ResponseWriter, r *http.Request) {
	userId, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}
	view := (&AdminView{}).convertGlobalConfig(ViewFileRequests, userId)

	if !view.ActiveUser.HasPermissionCreateFileRequests() {
		redirect(w, r, "admin")
		return
	}
	err = templateFolder.ExecuteTemplate(w, "uploadreq", view)
	helper.CheckIgnoreTimeout(err)
}

// Handling of /api
// If the user is authenticated, this menu lists all uploads and enables uploading new files
func showApiAdmin(w http.ResponseWriter, r *http.Request) {
	userId, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}
	view := (&AdminView{}).convertGlobalConfig(ViewAPI, userId)

	if configuration.GetEnvironment().DisableApiMenu && !view.ActiveUser.IsAdmin() {
		redirect(w, r, "admin")
		return
	}

	err = templateFolder.ExecuteTemplate(w, "api", view)
	helper.CheckIgnoreTimeout(err)
}

// Handling of /users
// If user is authenticated, this menu lists all users
func showUserAdmin(w http.ResponseWriter, r *http.Request) {
	userId, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}
	view := (&AdminView{}).convertGlobalConfig(ViewUsers, userId)
	if !view.ActiveUser.HasPermissionManageUsers() || configuration.Get().Authentication.Method == models.AuthenticationDisabled {
		redirect(w, r, "admin")
		return
	}
	err = templateFolder.ExecuteTemplate(w, "users", view)
	helper.CheckIgnoreTimeout(err)
}

// Handling of /api/
func processApi(w http.ResponseWriter, r *http.Request) {
	api.Process(w, r)
}

// Handling of /login
// Shows a login form. If not authenticated, client needs to wait for three seconds.
// If correct, a new session is created and the user is redirected to the admin menu
func showLogin(w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	_, ok, err := authentication.IsAuthenticated(w, r)
	if err != nil {
		errorHandling.RedirectToErrorPage(w, r, "Unable to log in", "The following error was raised: "+err.Error(), errorHandling.WidthDefault)
		return
	}
	if ok {
		redirect(w, r, "admin")
		return
	}
	if configuration.Get().Authentication.Method == models.AuthenticationHeader {
		errorHandling.RedirectToErrorPage(w, r, "Unauthorised",
			"No login information was sent from the authentication provider.", errorHandling.WidthDefault)
		return
	}
	if configuration.Get().Authentication.Method == models.AuthenticationOAuth2 {
		// If user clicked logout, force consent
		if r.URL.Query().Has("consent") {
			redirect(w, r, "oauth-login?consent=true")
		} else {
			redirect(w, r, "oauth-login")
		}
		return
	}
	err = r.ParseForm()
	if err != nil {
		fmt.Println("Invalid form data sent to server for /login")
		fmt.Println(err)
		return
	}
	user := r.PostForm.Get("username")
	pw := r.PostForm.Get("password")
	csfr := r.PostForm.Get("csrf-token")
	failedLogin := false
	failedCsrf := false
	if pw != "" && user != "" {
		ip := logging.GetIpAddress(r)
		if !ratelimiter.WaitOnLogin(r.Context(), ip) {
			http.Error(w, "Too many attempts. Please try again later.", http.StatusTooManyRequests)
			return
		}
		retrievedUser, validCredentials, validCsfr := authentication.IsCorrectUsernameAndPassword(r, user, pw, csfr)
		if validCredentials {
			startLocalLogin(w, r, retrievedUser)
			return
		}
		if validCsfr {
			logging.LogInvalidLogin(ip)
		}
		failedCsrf = !validCsfr
		failedLogin = true
	}
	err = templateFolder.ExecuteTemplate(w, "login", LoginView{
		IsFailedLogin: failedLogin,
		IsFailedCsfr:  failedCsrf,
		User:          user,
		IsAdminView:   false,
		PublicName:    configuration.Get().PublicName,
		CustomContent: customStaticInfo,
		CsrfToken:     csrftoken.Generate(w, csrftoken.TypeLogin),
		PasskeysAvailable: configuration.PasskeysAvailable(),
	})
	helper.CheckIgnoreTimeout(err)
}

// LoginView contains variables for the login template
type LoginView struct {
	PasskeysAvailable bool
	IsFailedLogin  bool
	IsFailedCsfr   bool
	IsAdminView    bool
	IsDownloadView bool
	User           string
	PublicName     string
	CsrfToken      string
	CustomContent  customStatic
}

// Handling of /d
// Checks if a file exists for the submitted ID
// If it exists, a download form is shown, or a password needs to be entered.
func showDownload(w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	if !ratelimiter.WaitOnFileId(r.Context(), logging.GetIpAddress(r)) {
		http.Error(w, "Too many attempts", http.StatusTooManyRequests)
		return
	}
	keyId := queryUrl(w, r, "id", errorHandling.TypeFileNotFound)
	file, ok := storage.GetFile(keyId)
	if !ok || file.IsFileRequest() {
		redirect(w, r, "error")
		return
	}

	config := configuration.Get()

	view := DownloadView{
		Name:               file.Name,
		Size:               file.Size,
		SizeBytes:          file.SizeBytes,
		ContentType:        file.ContentType,
		Id:                 file.Id,
		IsDownloadView:     true,
		EndToEndEncryption: file.Encryption.IsEndToEndEncrypted,
		PublicName:         config.PublicName,
		BaseUrl:            config.ServerUrl,
		IsFailedLogin:      false,
		UsesHttps:          configuration.UsesHttps(),
		CustomContent:      customStaticInfo,
	}

	if file.RequiresClientDecryption() {
		view.ClientSideDecryption = true
		if !file.Encryption.IsEndToEndEncrypted {
			cipher, err := encryption.GetCipherFromFile(file.Encryption)
			helper.Check(err)
			view.Cipher = base64.StdEncoding.EncodeToString(cipher)
		}
	}

	if file.PasswordHash != "" && !isValidPwCookie(r, file) {
		_ = r.ParseForm()
		enteredPassword := r.PostForm.Get("password")
		if enteredPassword == "" {
			view.IsPasswordView = true
			err := templateFolder.ExecuteTemplate(w, "download_password", view)
			helper.CheckIgnoreTimeout(err)
			return
		}

		ip := logging.GetIpAddress(r)
		if !ratelimiter.WaitOnDownloadPassword(r.Context(), ip) {
			http.Error(w, "Too many attempts. Please try again later.", http.StatusTooManyRequests)
			return
		}

		isValid, isLegacy := configuration.VerifyPassword(enteredPassword, file.PasswordHash, configuration.Get().Authentication.SaltFiles)
		if isValid {
			// Migrate legacy passwords to the new format
			// Will be removed in the future
			if isLegacy {
				file.PasswordHash = configuration.HashPassword(enteredPassword, false, "")
				database.SaveMetaData(file)
			}
			writeFilePwCookie(w, file)
			// redirect so that there is no post data to be resent if user refreshes page
			redirect(w, r, "d?id="+file.Id)
			return
		}
		view.IsFailedLogin = true
		view.IsPasswordView = true
		err := templateFolder.ExecuteTemplate(w, "download_password", view)
		helper.CheckIgnoreTimeout(err)
		return
	}

	err := templateFolder.ExecuteTemplate(w, "download", view)
	helper.CheckIgnoreTimeout(err)
}

// Handling of /h/ and /hotlink/
// Hotlinks an image or returns a static error image if image has expired
func showHotlink(w http.ResponseWriter, r *http.Request) {
	hotlinkId := strings.Replace(r.URL.Path, "/hotlink/", "", 1)
	hotlinkId = strings.Replace(hotlinkId, "/h/", "", 1)
	addNoCacheHeader(w)
	file, ok := storage.GetFileByHotlink(hotlinkId)
	if !ok || file.IsFileRequest() {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write(imageExpiredPicture)
		return
	}
	validFile := storage.ServeFile(file, w, r, false, true, false, true)
	if !validFile {
		// Only called if the file has already expired during the expiry check of storage.ServeFile()
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write(imageExpiredPicture)
		return
	}
}

// Checks if a file is associated with the GET parameter from the current URL
func queryUrl(w http.ResponseWriter, r *http.Request, keyword string, errorType int) string {
	keys, ok := r.URL.Query()[keyword]
	if !ok || len(keys[0]) < environment.MinLengthId {
		errorHandling.RedirectGenericErrorPage(w, r, errorType)
		return ""
	}
	return keys[0]
}

// Handling of /admin
// If user is authenticated, this menu lists all uploads and enables uploading new files
func showAdminMenu(w http.ResponseWriter, r *http.Request) {
	user, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}

	if encryption.UserEncryptionLevel(user, configuration.Get().Encryption.Level) == encryption.EndToEndEncryption {
		e2einfo := database.GetEnd2EndInfo(user.Id)
		if !e2einfo.HasBeenSetUp() {
			redirect(w, r, "e2eSetup")
			return
		}
	}

	view := (&AdminView{}).convertGlobalConfig(ViewMain, user)
	if len(configuration.GetEnvironment().ActiveDeprecations) > 0 {
		if user.IsSuperAdmin() {
			view.ShowDeprecationNotice = true
		}
	}

	err = templateFolder.ExecuteTemplate(w, "admin", view)
	helper.CheckIgnoreTimeout(err)
}

// Handling of /logs
// If user is authenticated, this menu shows the stored logs
func showLogs(w http.ResponseWriter, r *http.Request) {
	user, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}
	view := (&AdminView{}).convertGlobalConfig(ViewLogs, user)
	if !view.ActiveUser.HasPermissionManageLogs() {
		redirect(w, r, "admin")
		return
	}
	err = templateFolder.ExecuteTemplate(w, "logs", view)
	helper.CheckIgnoreTimeout(err)
}

func showE2ESetup(w http.ResponseWriter, r *http.Request) {
	user, err := authentication.GetUserFromRequest(r)
	if err != nil {
		panic(err)
	}
	e2einfo := database.GetEnd2EndInfo(user.Id)
	if encryption.UserEncryptionLevel(user, configuration.Get().Encryption.Level) != encryption.EndToEndEncryption && !e2einfo.HasBeenSetUp() {
		redirect(w, r, "admin")
		return
	}
	err = templateFolder.ExecuteTemplate(w, "e2esetup", e2ESetupView{
		UserID: user.Id,
		HasBeenSetup:  e2einfo.HasBeenSetUp(),
		PublicName:    configuration.Get().PublicName,
		CustomContent: customStaticInfo})
	helper.CheckIgnoreTimeout(err)
}

// DownloadView contains parameters for the download template
type DownloadView struct {
	Name                 string
	Size                 string
	SizeBytes            int64
	ContentType          string
	Id                   string
	Cipher               string
	PublicName           string
	BaseUrl              string
	IsFailedLogin        bool
	IsAdminView          bool
	IsDownloadView       bool
	IsPasswordView       bool
	ClientSideDecryption bool
	EndToEndEncryption   bool
	UsesHttps            bool
	CustomContent        customStatic
}

type e2ESetupView struct {
	UserID int
	IsAdminView    bool
	IsDownloadView bool
	HasBeenSetup   bool
	PublicName     string
	CustomContent  customStatic
}

// AdminView contains parameters for all admin-related pages
type AdminView struct {
	Items                 []models.FileApiOutput
	ApiKeys               []models.ApiKey
	Users                 []userInfo
	FileRequests          []models.FileRequest
	ActiveUser            models.User
	UserMap               map[int]*models.User
	ServerUrl             string
	PublicName            string
	IsAdminView           bool
	IsDownloadView        bool
	IsApiView             bool
	IsLogoutAvailable     bool
	IsUserTabAvailable    bool
	EndToEndEncryption    bool
	LoadE2EE bool
	EncryptionOverridesAvailable bool
	PlaintextUploadsAllowed bool
	IncludeFilename       bool
	IsInternalAuth        bool
	ShowApiMenu           bool
	ShowDeprecationNotice bool
	MaxFileSize           int
	ActiveView            int
	ChunkSize             int
	MaxParallelUploads    int
	DefaultDownloads      int
	DefaultExpiryDays     int
	MinLengthPassword     int
	FileRequestMaxFiles   int
	FileRequestMaxSize    int
	TotalFiles            int
	CpuLoad               int
	MemoryUsagePercent    int
	DiskUsagePercent      int
	DataServed            int64
	Uptime                int64
	TimeNow               int64
	TrafficSince          int64
	MemoryUsage           uint64
	MemoryTotal           uint64
	DiskUsage             uint64
	DiskTotal             uint64
	TotalTraffic          uint64

	CustomContent customStatic
}

// getUserMap needs to return the map with pointers; otherwise template cannot call
// functions associated with it
func getUserMap() map[int]*models.User {
	result := make(map[int]*models.User)
	users := database.GetAllUsers()
	for _, user := range users {
		result[user.Id] = &user
	}
	return result
}

const (
	// ViewMain is the identifier for the main menu
	ViewMain = iota
	// ViewLogs is the identifier for the log viewer menu
	ViewLogs
	// ViewAPI is the identifier for the API menu
	ViewAPI
	// ViewUsers is the identifier for the user management menu
	ViewUsers
	// ViewFileRequests is the identifier for the file request menu
	ViewFileRequests
	ViewAppearance
)

// Converts the globalConfig variable to an AdminView struct to pass the infos to
// the admin template
func (u *AdminView) convertGlobalConfig(view int, user models.User) *AdminView {
	var metaDataList []models.FileApiOutput
	var apiKeyList []models.ApiKey

	config := configuration.Get()
	u.IsInternalAuth = config.Authentication.Method == models.AuthenticationInternal
	u.ActiveUser = user
	u.UserMap = getUserMap()
	u.CustomContent = customStaticInfo
	switch view {
	case ViewMain:
		for _, element := range database.GetAllMetadata() {
			if element.UserId != user.Id && !user.HasPermissionListOtherUploads() {
				continue
			}
			fileInfo, err := element.ToFileApiOutput(config.ServerUrl, config.IncludeFilename)
			helper.Check(err)
			metaDataList = append(metaDataList, fileInfo)
		}
		metaDataList = sortMetaDataApi(metaDataList)
	case ViewAPI:
		for _, apiKey := range database.GetAllApiKeys() {
			// Double-checking if the owner of the API key exists
			// If the user was manually deleted from the database, this could lead to a crash
			// in the API view
			_, ok := u.UserMap[apiKey.UserId]
			if !ok {
				continue
			}
			if !apiKey.IsSystemKey && !apiKey.IsUploadRequestKey() {
				if apiKey.UserId == user.Id || user.HasPermissionManageApi() {
					apiKeyList = append(apiKeyList, apiKey)
				}
			}
		}
		apiKeyList = sortApiKeys(apiKeyList)
	case ViewLogs:
		u.TotalFiles = serverstats.GetTotalFiles()
		u.Uptime = serverstats.GetUptime()
		u.TotalTraffic, u.TrafficSince = serverstats.GetCurrentTraffic()
		_, u.MemoryUsage, u.MemoryTotal, u.MemoryUsagePercent = serverstats.GetMemoryInfo()
		_, u.DiskUsage, u.DiskTotal, u.DiskUsagePercent = serverstats.GetDiskInfo()
		u.CpuLoad = serverstats.GetCpuUsage()
	case ViewUsers:
		uploadCounts := storage.GetUploadCounts()
		u.Users = make([]userInfo, 0)
		for _, userEntry := range database.GetAllUsers() {
			userWithUploads := userInfo{
				UploadCount: uploadCounts[userEntry.Id],
				User:        userEntry,
			}
			if u.IsInternalAuth {
				state, err := database.GetTotp(userEntry.Id)
				switch {
				case err != nil:
					userWithUploads.TotpStatus = "Unavailable"
				case state.Enabled():
					userWithUploads.TotpStatus = "Enabled"
					userWithUploads.CanResetTotp = canResetTotp(user, userEntry)
				default:
					userWithUploads.TotpStatus = "Disabled"
				}
				if configuration.PasskeysAvailable() && err == nil {
					userWithUploads.PasskeyCount = len(state.Passkeys)
					userWithUploads.CanResetPasskeys = userWithUploads.PasskeyCount > 0 && canResetTotp(user, userEntry)
				}
			}
			// Otherwise the user is not shown as online, if /users is opened as first page
			if userEntry.Id == user.Id {
				userWithUploads.User.LastOnline = time.Now().Unix()
			}
			u.Users = append(u.Users, userWithUploads)
		}
	case ViewFileRequests:
		if !user.IsAdmin() {
			u.FileRequestMaxFiles = configuration.GetEnvironment().MaxFilesGuestUpload
			u.FileRequestMaxSize = configuration.GetEnvironment().MaxSizeGuestUploadMb
		}
		for _, fileRequest := range filerequest.GetAll() {
			// Double-checking if the owner of the file request exists
			// If the user was manually deleted from the database, this could lead to a crash
			// in the file request view
			_, ok := u.UserMap[fileRequest.UserId]
			if !ok {
				continue
			}
			if fileRequest.UserId != user.Id && !user.HasPermissionListOtherUploads() {
				continue
			}
			fileRequest.Files = sortMetaData(fileRequest.Files)
			u.FileRequests = append(u.FileRequests, fileRequest)
		}
	}

	showApiMenu := true
	if configuration.GetEnvironment().DisableApiMenu {
		showApiMenu = user.IsAdmin()
	}

	u.ServerUrl = config.ServerUrl
	u.Items = metaDataList
	u.PublicName = config.PublicName
	u.ApiKeys = apiKeyList
	u.TimeNow = time.Now().Unix()
	u.IsAdminView = true
	u.ActiveView = view
	u.MaxFileSize = config.MaxFileSizeMB
	u.IsLogoutAvailable = authentication.IsLogoutAvailable()
	u.ShowApiMenu = showApiMenu
	u.IsUserTabAvailable = config.Authentication.Method != models.AuthenticationDisabled
	u.EndToEndEncryption = encryption.UserEncryptionLevel(user, config.Encryption.Level) == encryption.EndToEndEncryption
	e2eInfo := database.GetEnd2EndInfo(user.Id)
	u.LoadE2EE = u.EndToEndEncryption || e2eInfo.HasBeenSetUp()
	u.EncryptionOverridesAvailable = encryption.UserPolicySupported(models.EncryptionPlain, config.Encryption.Level)
	u.PlaintextUploadsAllowed = encryption.UserUploadAllowed(user, config.Encryption.Level, false)
	u.MaxParallelUploads = config.MaxParallelUploads
	u.DefaultDownloads = configuration.GetEnvironment().DefaultDownloads
	u.DefaultExpiryDays = configuration.GetEnvironment().DefaultExpiryDays
	u.ChunkSize = config.ChunkSize
	u.IncludeFilename = config.IncludeFilename
	return u
}

// sortMetaDataApi arranges the provided array so that Fies are sorted by the most recent upload first and if that is equal,
// then by most time remaining first. If that is equal, then sort by ID.
func sortMetaDataApi(input []models.FileApiOutput) []models.FileApiOutput {
	sort.Slice(input[:], func(i, j int) bool {
		if input[i].UploadDate != input[j].UploadDate {
			return input[i].UploadDate > input[j].UploadDate
		}
		if input[i].ExpireAt != input[j].ExpireAt {
			return input[i].ExpireAt > input[j].ExpireAt
		}
		return input[i].Id > input[j].Id
	})
	return input
}

// sortMetaData arranges the provided array so that Fies are sorted by the most recent upload first then sort by ID.
// Currently only used for the files of File Requests, all others use sortMetaDataApi
func sortMetaData(input []models.File) []models.File {
	sort.Slice(input[:], func(i, j int) bool {
		if input[i].UploadDate != input[j].UploadDate {
			return input[i].UploadDate > input[j].UploadDate
		}
		return input[i].Id > input[j].Id
	})
	return input
}

// sortApiKeys arranges the provided array so that API keys are sorted by most recent usage first and if that is equal
// then by ID
func sortApiKeys(input []models.ApiKey) []models.ApiKey {
	sort.Slice(input[:], func(i, j int) bool {
		if input[i].LastUsed != input[j].LastUsed {
			return input[i].LastUsed > input[j].LastUsed
		}
		return input[i].Id < input[j].Id
	})
	return input
}

type userInfo struct {
	UploadCount  int
	User         models.User
	TotpStatus   string
	CanResetTotp bool
	PasskeyCount int
	CanResetPasskeys bool
}

// Handling of /publicUpload
func showPublicUpload(w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	fileRequestId := queryUrl(w, r, "id", errorHandling.TypeInvalidFileRequest)
	request, ok := filerequest.Get(fileRequestId)
	if !ok {
		errorHandling.RedirectGenericErrorPage(w, r, errorHandling.TypeInvalidFileRequest)
		return
	}
	owner, exists := database.GetUser(request.UserId)
	if !exists || !encryption.UserUploadAllowed(owner, configuration.Get().Encryption.Level, false) {
		errorHandling.RedirectGenericErrorPage(w, r, errorHandling.TypeInvalidFileRequest)
		return
	}
	if !request.IsUnlimitedTime() && request.Expiry < time.Now().Unix() {
		errorHandling.RedirectGenericErrorPage(w, r, errorHandling.TypeInvalidFileRequest)
		return
	}
	if !request.IsUnlimitedFiles() && request.UploadedFiles >= request.MaxFiles {
		errorHandling.RedirectGenericErrorPage(w, r, errorHandling.TypeInvalidFileRequest)
		return
	}
	apiKey := queryUrl(w, r, "key", errorHandling.TypeInvalidFileRequest)
	if subtle.ConstantTimeCompare([]byte(request.ApiKey), []byte(apiKey)) != 1 {
		errorHandling.RedirectGenericErrorPage(w, r, errorHandling.TypeInvalidFileRequest)
		return
	}

	config := configuration.Get()

	view := publicUploadView{
		PublicName:    config.PublicName,
		ChunkSize:     config.ChunkSize,
		MaxServerSize: config.MaxFileSizeMB,
		FileRequest:   &request,
		CustomContent: customStaticInfo,
	}

	err := templateFolder.ExecuteTemplate(w, "publicUpload", view)
	helper.CheckIgnoreTimeout(err)
}

// Handling of /uploadChunk
// If the user is authenticated, this parses the uploaded chunk and stores it
func uploadChunk(w http.ResponseWriter, r *http.Request) {
	encryption.PolicyMutex.RLock()
	defer encryption.PolicyMutex.RUnlock()
	sessionUser, err := authentication.GetUserFromRequest(r)
	if err != nil {
		http.Error(w, "Authentication required", http.StatusUnauthorized)
		return
	}
	user, exists := database.GetUser(sessionUser.Id)
	if !exists {
		http.Error(w, "Account no longer exists", http.StatusForbidden)
		return
	}
	expected := r.Header.Get("X-Gokapi-User")
	if (expected != "" && expected != strconv.Itoa(user.Id)) || (expected == "" && user.EncryptionMode != models.EncryptionInherit) {
		http.Error(w, "Account changed; reload the page", http.StatusForbidden)
		return
	}
	mode := r.Header.Get("X-Gokapi-E2EE")
	encrypted := mode == "true"
	if mode == "" && user.EncryptionMode == models.EncryptionInherit {
		encrypted = encryption.UserEncryptionLevel(user, configuration.Get().Encryption.Level) == encryption.EndToEndEncryption
	}
	if (mode != "" && mode != "true" && mode != "false") || !encryption.UserUploadAllowed(user, configuration.Get().Encryption.Level, encrypted) {
		http.Error(w, "Upload conflicts with the account encryption policy", http.StatusForbidden)
		return
	}
	if encrypted && user.EncryptionMode == models.EncryptionE2EE {
		info := database.GetEnd2EndInfo(user.Id)
		if !info.HasBeenSetUp() {
			http.Error(w, "Initialize E2EE before uploading", http.StatusForbidden)
			return
		}
	}
	maxUpload := int64(configuration.Get().MaxFileSizeMB) * 1024 * 1024
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	if r.ContentLength > maxUpload {
		responseError(w, storage.ErrorFileTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	_, err = fileupload.ProcessNewChunk(w, r, false, "", maxUpload, fileupload.ChunkScope{UserID: user.Id, Encrypted: encrypted})
	responseError(w, err)
}

// Outputs an error in json format if err!=nil
func responseError(w http.ResponseWriter, err error) {
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, "{\"Result\":\"error\",\"ErrorMessage\":\""+err.Error()+"\"}")
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			log.Println(err)
		}
	}
}

// Handling of /dh/?/?
// Hotlinks a file and has the filename in the URL
func downloadFileWithNameInUrl(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	serveFile(id, false, w, r)
}

// Handling of /downloadFile
// Outputs the file to the user and reduces the download remaining count for the file
func downloadFile(w http.ResponseWriter, r *http.Request) {
	id := queryUrl(w, r, "id", errorHandling.TypeFileNotFound)
	serveFile(id, true, w, r)
}

// Handling of /downloadPresigned
// Outputs the file to the user and reduces the download remaining count for the file, if requested
func downloadPresigned(w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	presignKey, ok := r.URL.Query()["key"]
	if !ok {
		responseError(w, storage.ErrorInvalidPresign)
		return
	}
	presignedUrl, ok := presign.Get(presignKey[0])
	if !ok {
		responseError(w, storage.ErrorInvalidPresign)
		return
	}
	files := make([]models.File, 0)
	for _, file := range presignedUrl.FileIds {
		storedFile, ok := storage.GetFile(file)
		if !ok {
			responseError(w, storage.ErrorFileNotFound)
			return
		}
		files = append(files, storedFile)
	}
	presign.Delete(presignedUrl.Id)

	if len(files) == 1 {
		file := files[0]
		forceDecryption := file.Encryption.IsEncrypted && !file.Encryption.IsEndToEndEncrypted
		storage.ServeFile(file, w, r, true, false, forceDecryption, false)
		return
	}
	storage.ServeFilesAsZip(files, presignedUrl.Filename, w, r)
}

func serveFile(id string, isRootUrl bool, w http.ResponseWriter, r *http.Request) {
	addNoCacheHeader(w)
	if !ratelimiter.WaitOnFileId(r.Context(), logging.GetIpAddress(r)) {
		http.Error(w, "Too many attempts", http.StatusTooManyRequests)
		return
	}
	savedFile, ok := storage.GetFile(id)

	if !ok || savedFile.IsFileRequest() {
		if isRootUrl {
			redirect(w, r, "error")
		} else {
			redirect(w, r, "../../error")
		}
		return
	}
	if savedFile.PasswordHash != "" {
		if !(isValidPwCookie(r, savedFile)) {
			if isRootUrl {
				redirect(w, r, "d?id="+savedFile.Id)
			} else {
				redirect(w, r, "../../d?id="+savedFile.Id)
			}
			return
		}
	}
	validFile := storage.ServeFile(savedFile, w, r, true, true, false, true)
	if !validFile {
		// Only called if the file has already expired during the expiry check of storage.ServeFile()
		if isRootUrl {
			redirect(w, r, "error")
		} else {
			redirect(w, r, "../../error")
		}
		return
	}
}

func requireLogin(next http.HandlerFunc, isUiCall, isPwChangeView bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		addNoCacheHeader(w)
		user, isLoggedIn, err := authentication.IsAuthenticated(w, r)
		if err != nil {
			errorHandling.RedirectToErrorPage(w, r, "Unable to log in", "The following error was raised: "+err.Error(), errorHandling.WidthDefault)
			return
		}
		if isLoggedIn {
			if user.ResetPassword && isUiCall && configuration.Get().Authentication.Method == models.AuthenticationInternal {
				if !isPwChangeView {
					redirect(w, r, mfaRoot(r)+"changePassword")
					return
				}
			}
			r = authentication.SetUserInRequest(r, user)
			next.ServeHTTP(w, r)
			return
		}
		if !isUiCall {
			w.WriteHeader(http.StatusUnauthorized)
			w.Header().Set("Content-Type", "application/json; charset=UTF-8")
			_, _ = io.WriteString(w, "{\"Result\":\"error\",\"ErrorMessage\":\"Not authenticated\"}")
			return
		}
		redirect(w, r, mfaRoot(r)+"login")
	}
}

type adminButtonContext struct {
	CurrentFile models.FileApiOutput
	ActiveUser  *models.User
}

// Used internally in templates to create buttons with user context
func newAdminButtonContext(file models.FileApiOutput, user models.User) adminButtonContext {
	return adminButtonContext{CurrentFile: file, ActiveUser: &user}
}

// Write a cookie if the user has entered a correct password for a password-protected file
func writeFilePwCookie(w http.ResponseWriter, file models.File) {
	http.SetCookie(w, &http.Cookie{
		Name:     "p" + file.Id,
		Value:    downloadPasswordToken.Generate(file.Id),
		Expires:  time.Now().Add(5 * time.Minute),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// Checks if a cookie contains the correct token for a password-protected file
func isValidPwCookie(r *http.Request, file models.File) bool {
	cookie, err := r.Cookie("p" + file.Id)
	if err != nil {
		return false
	}
	return downloadPasswordToken.IsValid(cookie.Value, file.Id)
}

// Adds a header to disable external caching
func addNoCacheHeader(w http.ResponseWriter) {
	w.Header().Set("cdn-cache-control", "no-store, no-cache")
	w.Header().Set("Cloudflare-CDN-Cache-Control", "no-store, no-cache")
	w.Header().Set("cache-control", "no-store, no-cache")
	w.Header().Set("Pragma", "no-cache")
}

func addCacheHeader(w http.ResponseWriter) {
	w.Header().Set("cdn-cache-control", "public, max-age=36000")
	w.Header().Set("Cloudflare-CDN-Cache-Control", "public, max-age=36000")
	w.Header().Set("cache-control", "public, max-age=36000")
}

// A view containing parameters for a generic template
type genericView struct {
	IsAdminView       bool
	IsDownloadView    bool
	IsGenericError    bool
	PublicName        string
	RedirectUrl       string
	ErrorTitle        string
	ErrorMessage      string
	ErrorOauthMessage string
	CsrfToken         string
	ErrorCardWidth    string
	ErrorId           int
	MinPasswordLength int
	CustomContent     customStatic
}

// A view containing parameters for an oauth error
type oauthErrorView struct {
	IsAdminView          bool
	IsDownloadView       bool
	PublicName           string
	IsAuthDenied         bool
	ErrorGenericMessage  string
	ErrorProvidedName    string
	ErrorProvidedMessage string
	CustomContent        customStatic
}

// A view containing parameters for the public upload page
type publicUploadView struct {
	IsAdminView    bool
	IsDownloadView bool
	PublicName     string
	ChunkSize      int
	MaxServerSize  int
	CustomContent  customStatic
	FileRequest    *models.FileRequest
}
