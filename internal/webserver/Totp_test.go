//go:build !integration && test

package webserver

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/authentication/csrftoken"
	"github.com/forceu/gokapi/internal/webserver/authentication/sessionmanager"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
)

func totpRequest(method, path string, fields url.Values, csrfType int, cookies ...*http.Cookie) *http.Request {
	if fields == nil {
		fields = url.Values{}
	}
	if csrfType >= 0 {
		w := httptest.NewRecorder()
		fields.Set("csrf-token", csrftoken.Generate(w, csrfType))
		cookies = append(cookies, w.Result().Cookies()...)
	}
	r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range cookies {
		if cookie != nil {
			r.AddCookie(cookie)
		}
	}
	return r
}

func totpResponseCookie(w *httptest.ResponseRecorder, name string) *http.Cookie {
	var result *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == name && c.Value != "" && c.MaxAge >= 0 {
			result = c
		}
	}
	return result
}

// Generate an independent RFC 6238 test code from the enrollment URI secret.
func testTotpCode(secret string, step int64) string {
	key, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff)%1000000)
}

func TestTotpLoginEnrollmentAndRecovery(t *testing.T) {
	// TestMain starts an HTTP server. Exercise the handlers as HTTPS requests
	// with a test-only transport configuration, without replacing global DB state.
	previousHTTPS := mfaHTTPS
	mfaHTTPS = func() bool { return true }
	t.Cleanup(func() { mfaHTTPS = previousHTTPS })

	const username = "totp-flow-test"
	const password = "totp-test-password"
	database.SaveUser(models.User{Name: username, Password: configuration.HashPassword(password, false, ""), UserLevel: models.UserLevelUser}, true)
	user, ok := database.GetUserByName(username)
	if !ok {
		t.Fatal("test user missing")
	}
	t.Cleanup(func() {
		totp.RevokeAccess(user.Id)
		database.DeleteApiKey("totp-permanent-key")
		database.DeleteUser(user.Id)
	})

	login := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		showLogin(w, totpRequest("POST", "/login", url.Values{"username": {username}, "password": {password}}, csrftoken.TypeLogin))
		return w
	}
	oldSession := totpResponseCookie(login(), "session_token")
	if oldSession == nil {
		t.Fatal("password-only login failed for unenrolled account")
	}
	database.SaveApiKey(models.ApiKey{Id: "totp-temporary-key", PublicId: "totp-temp", UserId: user.Id, IsSystemKey: true, Expiry: time.Now().Add(time.Minute).Unix()})
	database.SaveApiKey(models.ApiKey{Id: "totp-permanent-key", PublicId: "totp-perm", UserId: user.Id})

	settings := requireLogin(changeTotpSettings, true, false)
	postSettings := func(path string, fields url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		settings(w, totpRequest("POST", path, fields, csrftoken.TypeTotpSettings, cookies...))
		return w
	}
	page := httptest.NewRecorder()
	requireLogin(showAccountSecurity, true, false)(page, totpRequest("GET", "/account/security", nil, -1, oldSession))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Enable TOTP") {
		t.Fatal("security page failed")
	}
	setup := postSettings("/account/security/totp/setup", url.Values{"password": {password}}, oldSession)
	pendingCookie := totpResponseCookie(setup, totpPendingCookie)
	if setup.Code != http.StatusSeeOther || pendingCookie == nil || !pendingCookie.Secure || !pendingCookie.HttpOnly {
		t.Fatal("secure enrollment challenge missing")
	}
	state, err := database.GetTotp(user.Id)
	if err != nil || state.Enabled() {
		t.Fatal("unconfirmed enrollment enabled MFA", err)
	}
	pending, ok := totp.ReadPending(pendingCookie.Value, "enroll", false)
	if !ok || pending.Secret == "" {
		t.Fatal("missing enrollment secret")
	}
	page = httptest.NewRecorder()
	requireLogin(showAccountSecurity, true, false)(page, totpRequest("GET", "/account/security", nil, -1, oldSession, pendingCookie))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), pending.Secret) || !strings.Contains(page.Body.String(), "QRCode") {
		t.Fatal("QR setup page failed")
	}

	// An invalid code must not activate MFA.
	wrong := postSettings("/account/security/totp/confirm", url.Values{"code": {"bad"}}, oldSession, pendingCookie)
	pendingCookie = totpResponseCookie(wrong, totpPendingCookie)
	if pendingCookie == nil || !strings.Contains(wrong.Body.String(), "Invalid verification code") {
		t.Fatal("incorrect enrollment code was not rejected")
	}
	step := time.Now().Unix()/totp.Period
	confirm := postSettings("/account/security/totp/confirm", url.Values{"code": {testTotpCode(pending.Secret, step)}}, oldSession, pendingCookie)
	session := totpResponseCookie(confirm, "session_token")
	codes := regexp.MustCompile("[0-9a-f]{8}(-[0-9a-f]{8}){3}").FindAllString(confirm.Body.String(), -1)
	if confirm.Code != http.StatusOK || session == nil || len(codes) != totp.RecoveryCount {
		t.Fatal("enrollment did not create an authenticated session and recovery codes")
	}
	state, err = database.GetTotp(user.Id)
	if err != nil || !state.Enabled() || state.Generation == "" || len(state.RecoveryCodeHashes) != totp.RecoveryCount || strings.Contains(string(state.EncryptedSecret), pending.Secret) {
		t.Fatal("invalid persisted MFA state", err)
	}
	if err = totp.CheckKey(); err != nil {
		t.Fatal(err)
	}
	if _, ok := database.GetApiKey("totp-temporary-key"); ok {
		t.Fatal("temporary token was not revoked")
	}
	if _, ok := database.GetApiKey("totp-permanent-key"); !ok {
		t.Fatal("permanent API key was revoked")
	}
	if _, ok := sessionmanager.IsValidSession(httptest.NewRecorder(), totpRequest("GET", "/admin", nil, -1, oldSession), false, 0); ok {
		t.Fatal("pre-enrollment session was accepted")
	}
	if _, ok := sessionmanager.IsValidSession(httptest.NewRecorder(), totpRequest("GET", "/admin", nil, -1, session), false, 0); !ok {
		t.Fatal("post-enrollment session was rejected")
	}

	// Losing the persistent key must never silently create a new one.
	keyPath := filepath.Join(configuration.GetEnvironment().ConfigDir, "totp.key")
	if err := os.Rename(keyPath, keyPath+".bak"); err != nil {
		t.Fatal(err)
	}
	keyErr := totp.CheckKey()
	if err := os.Rename(keyPath+".bak", keyPath); err != nil {
		t.Fatal(err)
	}
	if keyErr == nil {
		t.Fatal("missing key did not fail closed")
	}

	start := func() *http.Cookie {
		w := login()
		if w.Code != http.StatusSeeOther || totpResponseCookie(w, "session_token") != nil {
			t.Fatal("password alone authenticated an MFA account")
		}
		pending := totpResponseCookie(w, totpPendingCookie)
		if pending == nil {
			t.Fatal("second factor challenge missing")
		}
		return pending
	}
	pendingLogin := start()
	partial := httptest.NewRecorder()
	requireLogin(handleGenerateAuthToken, false, false)(partial, totpRequest("GET", "/auth/token", nil, -1, pendingLogin))
	if partial.Code != http.StatusUnauthorized {
		t.Fatal("pending challenge granted API access")
	}
	partial = httptest.NewRecorder()
	requireLogin(showAdminMenu, true, false)(partial, totpRequest("GET", "/admin", nil, -1, pendingLogin))
	if partial.Header().Get("Location") != "login" {
		t.Fatal("pending challenge granted admin access")
	}
	page = httptest.NewRecorder()
	showTotpLogin(page, totpRequest("GET", "/login/totp", nil, -1, pendingLogin))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Two-factor authentication") {
		t.Fatal("second factor page failed")
	}
	verify := func(challenge *http.Cookie, code string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		showTotpLogin(w, totpRequest("POST", "/login/totp", url.Values{"code": {code}}, csrftoken.TypeTotpLogin, challenge))
		return w
	}
	wrong = verify(pendingLogin, "bad")
	pendingLogin = totpResponseCookie(wrong, totpPendingCookie)
	if pendingLogin == nil || totpResponseCookie(wrong, "session_token") != nil {
		t.Fatal("invalid code was not rejected")
	}
	// The next interval is within the allowed clock skew and is unused.
	nextStep := time.Now().Unix()/totp.Period + 1
	loginCode := testTotpCode(pending.Secret, nextStep)
	valid := verify(pendingLogin, loginCode)
	session = totpResponseCookie(valid, "session_token")
	if valid.Code != http.StatusSeeOther || session == nil {
		t.Fatal("valid authenticator code was rejected")
	}
	replay := verify(start(), loginCode)
	if totpResponseCookie(replay, "session_token") != nil {
		t.Fatal("TOTP replay authenticated")
	}
	recovery := verify(start(), codes[0])
	session = totpResponseCookie(recovery, "session_token")
	if recovery.Code != http.StatusSeeOther || session == nil {
		t.Fatal("valid recovery code was rejected")
	}
	replay = verify(start(), codes[0])
	if totpResponseCookie(replay, "session_token") != nil {
		t.Fatal("recovery code replay authenticated")
	}

	// Regeneration consumes a valid factor, revokes earlier sessions and replaces all codes.
	regenerated := postSettings("/account/security/totp/recovery/regenerate", url.Values{"password": {password}, "code": {codes[1]}}, session)
	newSession := totpResponseCookie(regenerated, "session_token")
	newCodes := regexp.MustCompile("[0-9a-f]{8}(-[0-9a-f]{8}){3}").FindAllString(regenerated.Body.String(), -1)
	if newSession == nil || len(newCodes) != totp.RecoveryCount {
		t.Fatal("recovery regeneration failed")
	}
	if _, ok := sessionmanager.IsValidSession(httptest.NewRecorder(), totpRequest("GET", "/admin", nil, -1, session), false, 0); ok {
		t.Fatal("session from old MFA generation was accepted")
	}
	if totpResponseCookie(verify(start(), codes[2]), "session_token") != nil {
		t.Fatal("old recovery code authenticated after regeneration")
	}
	disabled := postSettings("/account/security/totp/disable", url.Values{"password": {password}, "code": {newCodes[0]}}, newSession)
	state, err = database.GetTotp(user.Id)
	if disabled.Code != http.StatusOK || err != nil || state.Enabled() || state.Generation == "" {
		t.Fatal("TOTP disable failed", err)
	}
	if totpResponseCookie(login(), "session_token") == nil {
		t.Fatal("password-only login failed after authorized disable")
	}

	// Test actual administrative recovery, including reauthentication of the admin.
	targetSecret := totp.GenerateSecret()
	targetState, _, enabled, err := totp.Enroll(user.Id, state.Generation, targetSecret,
		testTotpCode(targetSecret, time.Now().Unix()/totp.Period), time.Now())
	if err != nil || !enabled {
		t.Fatal("target re-enrollment failed", err)
	}
	targetSessionRecorder := httptest.NewRecorder()
	sessionmanager.CreateSessionForGeneration(targetSessionRecorder, user.Id, targetState.Generation)
	targetSession := totpResponseCookie(targetSessionRecorder, "session_token")
	targetPending := start()

	database.SaveUser(models.User{Name:"totp-admin-test", Password:configuration.HashPassword(password, false, ""), UserLevel:models.UserLevelAdmin, Permissions:models.UserPermissionAll}, true)
	admin, ok := database.GetUserByName("totp-admin-test")
	if !ok {
		t.Fatal("admin test account missing")
	}
	t.Cleanup(func() {
		totp.RevokeAccess(admin.Id)
		database.DeleteUser(admin.Id)
	})
	adminSecret := totp.GenerateSecret()
	adminState, adminCodes, enabled, err := totp.Enroll(admin.Id, "", adminSecret,
		testTotpCode(adminSecret, time.Now().Unix()/totp.Period), time.Now())
	if err != nil || !enabled {
		t.Fatal("admin enrollment failed", err)
	}
	adminRecorder := httptest.NewRecorder()
	sessionmanager.CreateSessionForGeneration(adminRecorder, admin.Id, adminState.Generation)
	adminSession := totpResponseCookie(adminRecorder, "session_token")
	resetFields := url.Values{"password": {password}, "target": {fmt.Sprint(user.Id)}}
	rejected := postSettings("/account/security/totp/reset", resetFields, adminSession)
	if !strings.Contains(rejected.Body.String(), "Invalid or already used verification code") {
		t.Fatal("administrative reset bypassed the actor's second factor")
	}
	resetFields.Set("code", adminCodes[0])
	reset := postSettings("/account/security/totp/reset", resetFields, adminSession)
	state, err = database.GetTotp(user.Id)
	if reset.Code != http.StatusSeeOther || err != nil || state.Enabled() {
		t.Fatal("administrative recovery failed", err)
	}
	if _, ok := sessionmanager.IsValidSession(httptest.NewRecorder(), totpRequest("GET", "/admin", nil, -1, targetSession), false, 0); ok {
		t.Fatal("administrative recovery left an active session")
	}
	if totpResponseCookie(verify(targetPending, testTotpCode(targetSecret, time.Now().Unix()/totp.Period+1)), "session_token") != nil {
		t.Fatal("administrative recovery left an active pending challenge")
	}
}

func TestTotpAdministrativeResetPermissions(t *testing.T) {
	super := models.User{Id:1, UserLevel:models.UserLevelSuperAdmin, Permissions:models.UserPermissionAll}
	admin := models.User{Id:2, UserLevel:models.UserLevelAdmin, Permissions:models.UserPermissionAll}
	user := models.User{Id:3, UserLevel:models.UserLevelUser}
	if !canResetTotp(super, admin) || !canResetTotp(admin, user) ||
		canResetTotp(admin, super) || canResetTotp(user, admin) || canResetTotp(admin, admin) {
		t.Fatal("incorrect reset permissions")
	}
	otherAdmin := admin
	otherAdmin.Id = 4
	if canResetTotp(admin, otherAdmin) {
		t.Fatal("admin can reset another admin")
	}
}
