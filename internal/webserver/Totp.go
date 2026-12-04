package webserver

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/helper"
	"github.com/forceu/gokapi/internal/logging"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/api/mutex/apimutex"
	"github.com/forceu/gokapi/internal/webserver/authentication"
	"github.com/forceu/gokapi/internal/webserver/authentication/csrftoken"
	"github.com/forceu/gokapi/internal/webserver/authentication/sessionmanager"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
	"github.com/forceu/gokapi/internal/webserver/ratelimiter"
)

const totpPendingCookie = "gokapi_totp_pending"

var mfaHTTPS = configuration.UsesHttps

func mfaRoot(r *http.Request) string {
	return strings.Repeat("../", strings.Count(strings.Trim(r.URL.Path, "/"), "/"))
}

func mfaRedirect(w http.ResponseWriter, r *http.Request, target string) {
	w.Header().Set("Location", mfaRoot(r)+target)
	w.WriteHeader(http.StatusSeeOther)
}

func mfaHeaders(w http.ResponseWriter) {
	addNoCacheHeader(w)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'self'; object-src 'none'")
}

func mfaAvailable(w http.ResponseWriter) bool {
	mfaHeaders(w)
	if configuration.Get().Authentication.Method != models.AuthenticationInternal {
		http.Error(w, "Not found", http.StatusNotFound)
		return false
	}
	if !mfaHTTPS() {
		http.Error(w, "Two-factor authentication requires an HTTPS server URL.", http.StatusForbidden)
		return false
	}
	return true
}

func pendingValue(r *http.Request) string {
	cookie, err := r.Cookie(totpPendingCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func clearTotpPending(w http.ResponseWriter, r *http.Request) {
	if token := pendingValue(r); token != "" {
		totp.DeletePending(token)
		http.SetCookie(w, &http.Cookie{Name: totpPendingCookie, Path: "/", MaxAge: -1,
			HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	}
}

func setTotpPending(w http.ResponseWriter, r *http.Request, pending totp.Pending) bool {
	token, ok := totp.PutPending(pending)
	if !ok {
		clearTotpPending(w, r)
		return false
	}
	if previous := pendingValue(r); previous != "" {
		totp.DeletePending(previous)
	}
	http.SetCookie(w, &http.Cookie{
		Name: totpPendingCookie, Value: token, Path: "/", Expires: pending.Expires,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
	return true
}

func pendingMatches(pending totp.Pending, user models.User, state models.TotpCredential) bool {
	return pending.UserId == user.Id && pending.PasswordHash == user.Password &&
		pending.ResetPassword == user.ResetPassword && pending.Generation == state.Generation
}

func mfaError(w http.ResponseWriter, err error) {
	// Never include submitted passwords, codes or secret values in logs or responses.
	fmt.Println("TOTP operation failed:", err)
	http.Error(w, "Unable to complete authentication. Please try again or contact the administrator.", http.StatusServiceUnavailable)
}

func startLocalLogin(w http.ResponseWriter, r *http.Request, authenticated models.User) {
	clearPasskeyPending(w, r)
	id := strconv.Itoa(authenticated.Id)
	apimutex.Lock(apimutex.TypeUser, id)
	defer apimutex.Unlock(apimutex.TypeUser, id)
	user, exists := database.GetUser(authenticated.Id)
	if !exists || user.Password != authenticated.Password || user.ResetPassword != authenticated.ResetPassword {
		http.Error(w, "Authentication settings changed. Please log in again.", http.StatusUnauthorized)
		return
	}
	state, err := database.GetTotp(user.Id)
	if err != nil {
		mfaError(w, err)
		return
	}
	if !state.Enabled() {
		clearTotpPending(w, r)
		logging.LogValidLogin(user.Name)
		sessionmanager.CreateSessionForGeneration(w, user.Id, state.Generation)
		redirect(w, r, "admin")
		return
	}
	if !mfaAvailable(w) {
		return
	}
	pending := totp.NewPending("login", user.Id, user.Password, user.ResetPassword, state.Generation)
	if !setTotpPending(w, r, pending) {
		http.Error(w, "Too many pending logins. Please try again later.", http.StatusTooManyRequests)
		return
	}
	mfaRedirect(w, r, "login/totp")
}

type totpLoginView struct {
	PublicName string
	BaseHref   string
	CsrfToken  string
	Error      string
	Attempts   int
}

func renderTotpLogin(w http.ResponseWriter, r *http.Request, pending totp.Pending, message string) {
	view := totpLoginView{
		PublicName: configuration.Get().PublicName, BaseHref: mfaRoot(r),
		CsrfToken: csrftoken.Generate(w, csrftoken.TypeTotpLogin), Error: message,
		Attempts: pending.Attempts,
	}
	helper.CheckIgnoreTimeout(templateFolder.ExecuteTemplate(w, "totp_login", view))
}

func parseMfaForm(w http.ResponseWriter, r *http.Request, csrfType int) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	if err := r.ParseForm(); err != nil || !csrftoken.IsValid(r, csrfType, r.PostForm.Get("csrf-token")) {
		http.Error(w, "Invalid or expired form. Reload the page and try again.", http.StatusBadRequest)
		return false
	}
	return true
}

func showTotpLogin(w http.ResponseWriter, r *http.Request) {
	if !mfaAvailable(w) {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := pendingValue(r)
	pending, ok := totp.ReadPending(token, "login", false)
	if !ok {
		clearTotpPending(w, r)
		mfaRedirect(w, r, "login")
		return
	}
	id := strconv.Itoa(pending.UserId)
	apimutex.Lock(apimutex.TypeUser, id)
	defer apimutex.Unlock(apimutex.TypeUser, id)
	user, exists := database.GetUser(pending.UserId)
	state, err := database.GetTotp(pending.UserId)
	if err != nil {
		mfaError(w, err)
		return
	}
	if !exists || !state.Enabled() || !pendingMatches(pending, user, state) {
		clearTotpPending(w, r)
		mfaRedirect(w, r, "login")
		return
	}
	if r.Method == http.MethodGet {
		renderTotpLogin(w, r, pending, "")
		return
	}
	if !parseMfaForm(w, r, csrftoken.TypeTotpLogin) {
		return
	}
	if !ratelimiter.AllowTotp(id, logging.GetIpAddress(r)) {
		http.Error(w, "Too many verification attempts. Try again later.", http.StatusTooManyRequests)
		return
	}
	pending, ok = totp.ReadPending(token, "login", true)
	if !ok {
		clearTotpPending(w, r)
		mfaRedirect(w, r, "login")
		return
	}
	valid, err := totp.Verify(user.Id, pending.Generation, r.PostForm.Get("code"), time.Now())
	if err != nil {
		clearTotpPending(w, r)
		mfaError(w, err)
		return
	}
	if !valid {
		logging.LogInvalidLogin(logging.GetIpAddress(r))
		if !setTotpPending(w, r, pending) {
			mfaRedirect(w, r, "login")
			return
		}
		renderTotpLogin(w, r, pending, "Invalid or already used verification code.")
		return
	}
	clearTotpPending(w, r)
	logging.LogValidLogin(user.Name)
	sessionmanager.CreateSessionForGeneration(w, user.Id, pending.Generation)
	mfaRedirect(w, r, "admin")
}

type resetTotpTarget struct {
	Id       int
	Name     string
	Selected bool
}

type accountSecurityView struct {
	PasskeysAvailable bool
	Passkeys []passkeyView
	PasskeyResetTargets []resetTotpTarget
	PublicName      string
	BaseHref        string
	CsrfToken       string
	Username        string
	Enabled         bool
	RecoveryCount   int
	Secret          string
	ProvisioningURI string
	RecoveryCodes   []string
	ResetTargets    []resetTotpTarget
	Message         string
	IsError         bool
}

func canResetTotp(actor, target models.User) bool {
	return actor.Id != target.Id && actor.IsAdmin() && actor.HasPermissionManageUsers() &&
		!target.IsSuperAdmin() && (!target.IsAdmin() || actor.IsSuperAdmin())
}

func renderAccountSecurity(w http.ResponseWriter, r *http.Request, user models.User, state models.TotpCredential, pending totp.Pending, codes []string, message string, isError bool) {
	view := accountSecurityView{
		PublicName: configuration.Get().PublicName, BaseHref: mfaRoot(r),
		CsrfToken: csrftoken.Generate(w, csrftoken.TypeTotpSettings),
		Username: user.Name, Enabled: state.Enabled(), RecoveryCount: len(state.RecoveryCodeHashes),
		RecoveryCodes: codes, Message: message, IsError: isError,
	}
	view.PasskeysAvailable = configuration.PasskeysAvailable()
	if view.PasskeysAvailable {
		view.Passkeys = passkeyViews(state)
	}
	if pending.Kind == "enroll" && pendingMatches(pending, user, state) && !state.Enabled() {
		view.Secret = pending.Secret
		view.ProvisioningURI = totp.ProvisioningURI(view.PublicName, user.Name, pending.Secret)
	}
	if user.IsAdmin() && user.HasPermissionManageUsers() {
		selected, _ := strconv.Atoi(r.URL.Query().Get("reset"))
		for _, target := range database.GetAllUsers() {
			if !canResetTotp(user, target) {
				continue
			}
			targetState, err := database.GetTotp(target.Id)
			if err != nil {
				mfaError(w, err)
				return
			}
			if view.PasskeysAvailable && len(targetState.Passkeys) != 0 {
				view.PasskeyResetTargets = append(view.PasskeyResetTargets, resetTotpTarget{target.Id, target.Name, target.Id == selected})
			}
			if targetState.Enabled() {
				view.ResetTargets = append(view.ResetTargets, resetTotpTarget{target.Id, target.Name, target.Id == selected})
			}
		}
	}
	helper.CheckIgnoreTimeout(templateFolder.ExecuteTemplate(w, "account_security", view))
}

func showAccountSecurity(w http.ResponseWriter, r *http.Request) {
	if !mfaAvailable(w) {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	user, err := authentication.GetUserFromRequest(r)
	if err != nil {
		http.Error(w, "Authentication required", http.StatusUnauthorized)
		return
	}
	state, err := database.GetTotp(user.Id)
	if err != nil {
		mfaError(w, err)
		return
	}
	pending, _ := totp.ReadPending(pendingValue(r), "enroll", false)
	renderAccountSecurity(w, r, user, state, pending, nil, "", false)
}

func changeTotpSettings(w http.ResponseWriter, r *http.Request) {
	if !mfaAvailable(w) {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !parseMfaForm(w, r, csrftoken.TypeTotpSettings) {
		return
	}
	actor, err := authentication.GetUserFromRequest(r)
	if err != nil {
		http.Error(w, "Authentication required", http.StatusUnauthorized)
		return
	}
	id := strconv.Itoa(actor.Id)
	apimutex.Lock(apimutex.TypeUser, id)
	locked := true
	defer func() {
		if locked {
			apimutex.Unlock(apimutex.TypeUser, id)
		}
	}()
	user, exists := database.GetUser(actor.Id)
	if !exists || user.ResetPassword || !sessionmanager.GenerationMatches(r, actor.Id) {
		http.Error(w, "Authentication required", http.StatusUnauthorized)
		return
	}
	state, err := database.GetTotp(user.Id)
	if err != nil {
		mfaError(w, err)
		return
	}
	if !ratelimiter.AllowTotp(id, logging.GetIpAddress(r)) {
		http.Error(w, "Too many verification attempts. Try again later.", http.StatusTooManyRequests)
		return
	}
	action := r.URL.Path
	failed := func(message string) {
		renderAccountSecurity(w, r, user, state, totp.Pending{}, nil, message, true)
	}

	if action == "/account/security/totp/confirm" {
		pending, ok := totp.ReadPending(pendingValue(r), "enroll", true)
		if !ok || !pendingMatches(pending, user, state) || state.Enabled() {
			clearTotpPending(w, r)
			failed("Enrollment expired. Please start again.")
			return
		}
		next, codes, valid, err := totp.Enroll(user.Id, pending.Generation, pending.Secret, r.PostForm.Get("code"), time.Now())
		if err != nil {
			clearTotpPending(w, r)
			mfaError(w, err)
			return
		}
		if !valid {
			if setTotpPending(w, r, pending) {
				renderAccountSecurity(w, r, user, state, pending, nil, "Invalid verification code.", true)
			} else {
				failed("Enrollment expired. Please start again.")
			}
			return
		}
		clearTotpPending(w, r)
		logging.LogTotpChange("enabled", user, user)
		sessionmanager.CreateSessionForGeneration(w, user.Id, next.Generation)
		renderAccountSecurity(w, r, user, next, totp.Pending{}, codes, "Two-factor authentication enabled.", false)
		return
	}

	validPassword, _ := configuration.VerifyPassword(r.PostForm.Get("password"), user.Password, configuration.Get().Authentication.SaltAdmin)
	if !validPassword {
		logging.LogInvalidLogin(logging.GetIpAddress(r))
		failed("Incorrect current password.")
		return
	}

	if action == "/account/security/totp/setup" {
		if state.Enabled() {
			failed("Two-factor authentication is already enabled.")
			return
		}
		pending := totp.NewPending("enroll", user.Id, user.Password, user.ResetPassword, state.Generation)
		pending.Secret = totp.GenerateSecret()
		if !setTotpPending(w, r, pending) {
			http.Error(w, "Too many pending requests. Please try again later.", http.StatusTooManyRequests)
			return
		}
		mfaRedirect(w, r, "account/security")
		return
	}

	if state.Enabled() {
		valid, err := totp.Verify(user.Id, state.Generation, r.PostForm.Get("code"), time.Now())
		if err != nil {
			mfaError(w, err)
			return
		}
		if !valid {
			logging.LogInvalidLogin(logging.GetIpAddress(r))
			failed("Invalid or already used verification code.")
			return
		}
	}

	switch action {
	case "/account/security/totp/disable":
		if !state.Enabled() {
			failed("Two-factor authentication is already disabled.")
			return
		}
		next, err := totp.Reset(user.Id)
		if err != nil {
			mfaError(w, err)
			return
		}
		clearTotpPending(w, r)
		logging.LogTotpChange("disabled", user, user)
		sessionmanager.CreateSessionForGeneration(w, user.Id, next.Generation)
		renderAccountSecurity(w, r, user, next, totp.Pending{}, nil, "Two-factor authentication disabled.", false)
	case "/account/security/totp/recovery/regenerate":
		if !state.Enabled() {
			failed("Enable two-factor authentication first.")
			return
		}
		next, codes, err := totp.Regenerate(user.Id)
		if err != nil {
			mfaError(w, err)
			return
		}
		clearTotpPending(w, r)
		logging.LogTotpChange("recovery codes regenerated", user, user)
		sessionmanager.CreateSessionForGeneration(w, user.Id, next.Generation)
		renderAccountSecurity(w, r, user, next, totp.Pending{}, codes, "New recovery codes generated.", false)
	case "/account/security/totp/reset":
		targetId, err := strconv.Atoi(r.PostForm.Get("target"))
		if err != nil || targetId <= 0 || targetId == user.Id {
			http.Error(w, "Invalid account", http.StatusBadRequest)
			return
		}
		// Avoid taking two striped user locks at once.
		apimutex.Unlock(apimutex.TypeUser, id)
		locked = false
		targetKey := strconv.Itoa(targetId)
		apimutex.Lock(apimutex.TypeUser, targetKey)
		defer apimutex.Unlock(apimutex.TypeUser, targetKey)
		currentActor, actorExists := database.GetUser(user.Id)
		target, targetExists := database.GetUser(targetId)
		if !actorExists || !targetExists || currentActor.Password != user.Password ||
			currentActor.ResetPassword || !sessionmanager.GenerationMatches(r, user.Id) ||
			!canResetTotp(currentActor, target) {
			http.Error(w, "Not authorized to reset this account.", http.StatusForbidden)
			return
		}
		if _, err := totp.Reset(target.Id); err != nil {
			mfaError(w, err)
			return
		}
		logging.LogTotpChange("reset by administrator", target, currentActor)
		mfaRedirect(w, r, "account/security")
	default:
		http.NotFound(w, r)
	}
}
