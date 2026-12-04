package webserver

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/logging"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/api/mutex/apimutex"
	"github.com/forceu/gokapi/internal/webserver/authentication"
	"github.com/forceu/gokapi/internal/webserver/authentication/passkey"
	"github.com/forceu/gokapi/internal/webserver/authentication/sessionmanager"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
	"github.com/forceu/gokapi/internal/webserver/ratelimiter"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const passkeyCookie = "gokapi_passkey_pending"

type passkeyRequest struct {
	Name string `json:"name"`
	ID string `json:"id"`
	Password string `json:"password"`
	Code string `json:"code"`
	Target int `json:"target"`
	Conditional bool `json:"conditional"`
}

type passkeyView struct {
	ID string
	Name string
	RPID string
	Created string
	LastUsed string
}

func passkeyViews(state models.TotpCredential) []passkeyView {
	views := make([]passkeyView, 0, len(state.Passkeys))
	for _, record := range state.Passkeys {
		v := passkeyView{ID: record.ID, Name: record.Name, RPID: record.RPID,
			Created: time.Unix(record.CreatedAt, 0).UTC().Format("2006-01-02 15:04 UTC"), LastUsed: "Never"}
		if record.LastUsedAt > 0 { v.LastUsed = time.Unix(record.LastUsedAt, 0).UTC().Format("2006-01-02 15:04 UTC") }
		views = append(views, v)
	}
	return views
}

func passkeyJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func passkeyError(w http.ResponseWriter, status int, message string) {
	passkeyJSON(w, status, map[string]string{"error": message})
}

// All passkey endpoints accept only same-origin JSON POSTs. Exact Origin
// validation and a non-simple header prevent cross-site form and fetch attacks.
func passkeyRequestAllowed(w http.ResponseWriter, r *http.Request) bool {
	mfaHeaders(w)
	origin, _, ok := configuration.PasskeyOrigin()
	if !ok {
		passkeyError(w, http.StatusNotFound, "Passkeys are unavailable.")
		return false
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		passkeyError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" || r.Header.Get("Origin") != origin ||
		r.Header.Get("X-Gokapi-Passkey") != "1" {
		passkeyError(w, http.StatusForbidden, "Invalid request origin.")
		return false
	}
	if !ratelimiter.AllowPasskey("", logging.GetIpAddress(r)) {
		passkeyError(w, http.StatusTooManyRequests, "Too many requests. Try again later.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	return true
}

func decodePasskeyRequest(w http.ResponseWriter, r *http.Request) (passkeyRequest, bool) {
	var req passkeyRequest
	d := json.NewDecoder(r.Body)
	if err := d.Decode(&req); err != nil || d.Decode(new(any)) != io.EOF {
		passkeyError(w, http.StatusBadRequest, "Invalid request.")
		return req, false
	}
	return req, true
}

func passkeyPendingValue(r *http.Request) string {
	cookie, err := r.Cookie(passkeyCookie)
	if err != nil { return "" }
	return cookie.Value
}

func clearPasskeyPending(w http.ResponseWriter, r *http.Request) {
	if value := passkeyPendingValue(r); value != "" {
		passkey.Delete(value)
		http.SetCookie(w, &http.Cookie{Name:passkeyCookie, Path:"/", MaxAge:-1, HttpOnly:true, Secure:true, SameSite:http.SameSiteStrictMode})
	}
}

func setPasskeyPending(w http.ResponseWriter, r *http.Request, p passkey.Pending) bool {
	clearPasskeyPending(w, r)
	token, ok := passkey.Put(p)
	if !ok {
		passkeyError(w, http.StatusTooManyRequests, "Too many pending requests.")
		return false
	}
	http.SetCookie(w, &http.Cookie{Name:passkeyCookie, Value:token, Path:"/", MaxAge:int(passkey.Lifetime.Seconds()),
		HttpOnly:true, Secure:true, SameSite:http.SameSiteStrictMode})
	return true
}

func claimPasskeyPending(w http.ResponseWriter, r *http.Request, kind string) (passkey.Pending, bool) {
	p, ok := passkey.Claim(passkeyPendingValue(r), kind)
	clearPasskeyPending(w, r)
	origin, _, available := configuration.PasskeyOrigin()
	if !ok || !available || p.Origin != origin {
		passkeyError(w, http.StatusUnauthorized, "Passkey request expired. Please try again.")
		return p, false
	}
	return p, true
}

func rejectPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	logging.LogInvalidLogin(logging.GetIpAddress(r))
	passkeyError(w, http.StatusUnauthorized, "Passkey authentication failed.")
}

func beginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	if !passkeyRequestAllowed(w, r) { return }
	req, ok := decodePasskeyRequest(w, r)
	if !ok { return }
	if _, loggedIn, _ := authentication.IsAuthenticated(w, r); loggedIn {
		passkeyError(w, http.StatusConflict, "Already authenticated.")
		return
	}
	rp, err := passkey.RelyingParty()
	if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Passkeys unavailable."); return }
	started := time.Now().UnixNano()
	var options *protocol.CredentialAssertion
	var session *webauthn.SessionData
	if req.Conditional {
		options, session, err = rp.BeginDiscoverableMediatedLogin(protocol.MediationConditional)
	} else {
		options, session, err = rp.BeginDiscoverableLogin()
	}
	if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Unable to start passkey authentication."); return }
	origin, _, _ := configuration.PasskeyOrigin()
	if setPasskeyPending(w, r, passkey.Pending{Kind:"login", Origin:origin, Session:*session, StartedAt:started}) {
		passkeyJSON(w, http.StatusOK, options)
	}
}

func finishPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	if !passkeyRequestAllowed(w, r) { return }
	p, ok := claimPasskeyPending(w, r, "login")
	if !ok { return }
	if _, loggedIn, _ := authentication.IsAuthenticated(w, r); loggedIn {
		passkeyError(w, http.StatusConflict, "Already authenticated.")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponse(r)
	if err != nil { rejectPasskeyLogin(w, r); return }
	id, ok := passkey.UserID(parsed.Response.UserHandle)
	if !ok { rejectPasskeyLogin(w, r); return }
	key := strconv.Itoa(id)
	apimutex.Lock(apimutex.TypeUser, key)
	defer apimutex.Unlock(apimutex.TypeUser, key)
	if !ratelimiter.AllowPasskey(key, logging.GetIpAddress(r)) {
		passkeyError(w, http.StatusTooManyRequests, "Too many requests. Try again later.")
		return
	}
	user, exists := database.GetUser(id)
	state, err := database.GetTotp(id)
	if err != nil || !exists || user.ResetPassword || state.SecurityChangedAt > p.StartedAt ||
		!bytes.Equal(state.PasskeyUserHandle, parsed.Response.UserHandle) {
		rejectPasskeyLogin(w, r); return
	}
	_, rpID, _ := configuration.PasskeyOrigin()
	waUser, err := passkey.NewUser(user, state, state.PasskeyUserHandle, rpID)
	if err != nil { rejectPasskeyLogin(w, r); return }
	rp, err := passkey.RelyingParty()
	if err != nil { rejectPasskeyLogin(w, r); return }
	_, credential, err := rp.ValidatePasskeyLogin(func(rawID, handle []byte) (webauthn.User, error) {
		if !bytes.Equal(handle, waUser.Handle) { return nil, passkey.ErrInvalid }
		for _, c := range waUser.Credentials {
			if bytes.Equal(rawID, c.ID) { return waUser, nil }
		}
		return nil, passkey.ErrInvalid
	}, p.Session, parsed)
	if err != nil || passkey.RecordLogin(waUser, rpID, credential) != nil {
		rejectPasskeyLogin(w, r); return
	}
	clearTotpPending(w, r)
	logging.LogValidLogin(user.Name)
	logging.LogPasskeyChange("login", user, user)
	sessionmanager.CreatePasskeySession(w, id, state.Generation)
	passkeyJSON(w, http.StatusOK, map[string]bool{"ok":true})
}

// The caller holds the account lock. The fresh password and TOTP (when enabled)
// are required for changes that grant or revoke access.
func passkeyActor(w http.ResponseWriter, r *http.Request, actor models.User) (models.User, models.TotpCredential, bool) {
	user, exists := database.GetUser(actor.Id)
	state, err := database.GetTotp(actor.Id)
	if err != nil || !exists || user.ResetPassword || !sessionmanager.GenerationMatches(r, actor.Id) {
		passkeyError(w, http.StatusUnauthorized, "Please log in again.")
		return user, state, false
	}
	return user, state, true
}

func reauthenticatePasskey(w http.ResponseWriter, r *http.Request, user models.User, state models.TotpCredential, req passkeyRequest) (models.TotpCredential, bool) {
	if !ratelimiter.AllowTotp(strconv.Itoa(user.Id), logging.GetIpAddress(r)) {
		passkeyError(w, http.StatusTooManyRequests, "Too many verification attempts.")
		return state, false
	}
	valid, _ := configuration.VerifyPassword(req.Password, user.Password, configuration.Get().Authentication.SaltAdmin)
	if valid && state.Enabled() {
		var err error
		valid, err = totp.Verify(user.Id, state.Generation, req.Code, time.Now())
		if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Unable to verify credentials."); return state, false }
		if valid {
			state, err = database.GetTotp(user.Id)
			if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Unable to verify credentials."); return state, false }
		}
	}
	if !valid {
		logging.LogInvalidLogin(logging.GetIpAddress(r))
		passkeyError(w, http.StatusUnauthorized, "Incorrect password or verification code.")
	}
	return state, valid
}

func beginPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	if !passkeyRequestAllowed(w, r) { return }
	req, ok := decodePasskeyRequest(w, r)
	if !ok { return }
	if !passkey.ValidName(req.Name) { passkeyError(w, http.StatusBadRequest, "Enter a passkey name (1-80 characters)."); return }
	actor, err := authentication.GetUserFromRequest(r)
	if err != nil { passkeyError(w, http.StatusUnauthorized, "Authentication required."); return }
	key := strconv.Itoa(actor.Id)
	apimutex.Lock(apimutex.TypeUser, key)
	defer apimutex.Unlock(apimutex.TypeUser, key)
	user, state, ok := passkeyActor(w, r, actor)
	if !ok { return }
	if len(state.Passkeys) >= passkey.MaxCredentials {
		passkeyError(w, http.StatusBadRequest, "Passkey limit reached."); return
	}
	state, ok = reauthenticatePasskey(w, r, user, state, req)
	if !ok { return }
	handle := state.PasskeyUserHandle
	if len(handle) == 0 { handle = passkey.NewHandle(user.Id) }
	origin, rpID, _ := configuration.PasskeyOrigin()
	waUser, err := passkey.NewUser(user, state, handle, rpID)
	if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Unable to load credentials."); return }
	rp, err := passkey.RelyingParty()
	if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Passkeys unavailable."); return }
	exclusions := make([]protocol.CredentialDescriptor, 0, len(waUser.Credentials))
	for _, c := range waUser.Credentials { exclusions = append(exclusions, c.Descriptor()) }
	options, session, err := rp.BeginRegistration(waUser, webauthn.WithExclusions(exclusions))
	if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Unable to start enrollment."); return }
	if setPasskeyPending(w, r, passkey.Pending{Kind:"register", UserID:user.Id, PasswordHash:user.Password, Generation:state.Generation,
		Origin:origin, Name:req.Name, Session:*session, StartedAt:time.Now().UnixNano()}) {
		passkeyJSON(w, http.StatusOK, options)
	}
}

func finishPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	if !passkeyRequestAllowed(w, r) { return }
	p, ok := claimPasskeyPending(w, r, "register")
	if !ok { return }
	actor, err := authentication.GetUserFromRequest(r)
	if err != nil || p.UserID != actor.Id { passkeyError(w, http.StatusUnauthorized, "Authentication required."); return }
	key := strconv.Itoa(actor.Id)
	apimutex.Lock(apimutex.TypeUser, key)
	defer apimutex.Unlock(apimutex.TypeUser, key)
	user, state, ok := passkeyActor(w, r, actor)
	if !ok { return }
	if state.Generation != p.Generation || user.Password != p.PasswordHash || len(state.Passkeys) >= passkey.MaxCredentials {
		passkeyError(w, http.StatusUnauthorized, "Authentication settings changed."); return
	}
	_, rpID, _ := configuration.PasskeyOrigin()
	waUser, err := passkey.NewUser(user, state, p.Session.UserID, rpID)
	if err != nil { passkeyError(w, http.StatusBadRequest, "Invalid passkey enrollment."); return }
	rp, err := passkey.RelyingParty()
	if err != nil { passkeyError(w, http.StatusServiceUnavailable, "Passkeys unavailable."); return }
	credential, err := rp.FinishRegistration(waUser, p.Session, r)
	if err != nil { passkeyError(w, http.StatusBadRequest, "Passkey verification failed."); return }
	next, err := passkey.Register(waUser, rpID, p.Name, credential)
	if err != nil { passkeyError(w, http.StatusConflict, "Unable to save passkey."); return }
	clearTotpPending(w, r)
	logging.LogPasskeyChange("registered", user, user)
	sessionmanager.CreateSessionForGeneration(w, user.Id, next.Generation)
	passkeyJSON(w, http.StatusOK, map[string]bool{"ok":true})
}

func changePasskeys(w http.ResponseWriter, r *http.Request) {
	if !passkeyRequestAllowed(w, r) { return }
	req, ok := decodePasskeyRequest(w, r)
	if !ok { return }
	actor, err := authentication.GetUserFromRequest(r)
	if err != nil { passkeyError(w, http.StatusUnauthorized, "Authentication required."); return }
	key := strconv.Itoa(actor.Id)
	apimutex.Lock(apimutex.TypeUser, key)
	locked := true
	defer func() { if locked { apimutex.Unlock(apimutex.TypeUser, key) } }()
	user, state, ok := passkeyActor(w, r, actor)
	if !ok { return }
	if r.URL.Path == "/account/security/passkey/rename" {
		if err := passkey.Rename(user.Id, state, req.ID, req.Name); err != nil {
			passkeyError(w, http.StatusBadRequest, "Unable to rename passkey."); return
		}
		logging.LogPasskeyChange("renamed", user, user)
		passkeyJSON(w, http.StatusOK, map[string]bool{"ok":true})
		return
	}
	state, ok = reauthenticatePasskey(w, r, user, state, req)
	if !ok { return }
	switch r.URL.Path {
	case "/account/security/passkey/delete":
		next, err := passkey.Remove(user.Id, state, req.ID)
		if err != nil { passkeyError(w, http.StatusBadRequest, "Unable to remove passkey."); return }
		clearPasskeyPending(w, r)
		clearTotpPending(w, r)
		logging.LogPasskeyChange("removed", user, user)
		sessionmanager.CreateSessionForGeneration(w, user.Id, next.Generation)
	case "/account/security/passkey/reset":
		if req.Target <= 0 || req.Target == user.Id { passkeyError(w, http.StatusBadRequest, "Invalid account."); return }
		apimutex.Unlock(apimutex.TypeUser, key)
		locked = false
		targetKey := strconv.Itoa(req.Target)
		apimutex.Lock(apimutex.TypeUser, targetKey)
		defer apimutex.Unlock(apimutex.TypeUser, targetKey)
		current, actorExists := database.GetUser(user.Id)
		target, targetExists := database.GetUser(req.Target)
		if !actorExists || !targetExists || current.Password != user.Password || current.ResetPassword ||
			!sessionmanager.GenerationMatches(r, user.Id) || !canResetTotp(current, target) {
			passkeyError(w, http.StatusForbidden, "Not authorized."); return
		}
		if _, err := passkey.Reset(target.Id); err != nil { passkeyError(w, http.StatusServiceUnavailable, "Unable to reset passkeys."); return }
		logging.LogPasskeyChange("reset by administrator", target, current)
	default:
		http.NotFound(w, r); return
	}
	passkeyJSON(w, http.StatusOK, map[string]bool{"ok":true})
}
