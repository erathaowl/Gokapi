package sessionmanager

/**
Manages the sessions for the admin user or to access password-protected files
*/

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/helper"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/api/mutex/apimutex"
)

// After that time a session ID will be rotated
const renewalTime = 12 * time.Hour

// If no login occurred during this time, the admin session will be deleted. Default 7 days
const sessionLifetime = 7 * 24 * time.Hour

// After that time the user is forced to log in again, even if the session was active the whole time
// If the user has not been using the session for at least 4 hours and the expiry would be in the next
// gracePeriodNonOauth: The session will expire to have a graceful logout experience
const forceLoginAfter = 32 * 24 * time.Hour

// If within the next 48 hours the session will expire, display a graceful login again.
// This is only for non-OIDC logins
const gracePeriodNonOauth = 48 * time.Hour

// If within the next hour the session will expire, display a graceful login again.
// This is only for OIDC logins to prevent redirect loops
const gracePeriodOauth = 1 * time.Hour

const lengthSessionId = 60

// IsValidSession checks if the user is submitting a valid session token
// If a valid session is found, useSession will be called
// Returns true if authenticated, otherwise false
func IsValidSession(w http.ResponseWriter, r *http.Request, isOauth bool, OAuthRecheckInterval int) (models.User, bool) {
	cookie, err := r.Cookie("session_token")
	if err == nil {
		sessionString := cookie.Value
		if sessionString != "" {
			// Hash session string so it is not stored in plain text in the database
			sessionId := helper.Sha256Sum(sessionString)
			session, ok := database.GetSession(sessionId)
			if ok {
				// Password resets and MFA changes share this lock with session renewal.
				userId := session.UserId
				id := strconv.Itoa(userId)
				apimutex.Lock(apimutex.TypeUser, id)
				defer apimutex.Unlock(apimutex.TypeUser, id)
				session, ok = database.GetSession(sessionId)
				if !ok || session.UserId != userId {
					return models.User{}, false
				}
				user, userExists := database.GetUser(session.UserId)
				if !userExists {
					database.DeleteSession(sessionId)
					return models.User{}, false
				}
				generation := ""
				if !isOauth {
					if !GenerationMatches(r, user.Id) {
						database.DeleteSession(sessionId)
						return models.User{}, false
					}
					generation = cookieGeneration(sessionString)
				}
				return user, useSession(w, sessionId, session, isOauth, OAuthRecheckInterval, user, generation)
			}
		}
	}
	return models.User{}, false
}

// useSession checks if a session is still valid. It Changes the session string
// if it has been used for more than an hour to limit session hijacking
// Returns true if session is still valid
// Returns false if session is invalid (and deletes it)
func useSession(w http.ResponseWriter, id string, session models.Session, isOauth bool, OAuthRecheckInterval int, user models.User, generation string) bool {
	if hasSessionExpired(session, user, isOauth) {
		database.DeleteSession(id)
		return false
	}
	if session.RenewAt < time.Now().Unix() {
		createSession(w, isOauth, OAuthRecheckInterval, session.UserId, session.Expiry, generation)
		database.DeleteSession(id)
	}
	go database.UpdateUserLastOnline(user.Id)
	return true
}

func hasSessionExpired(session models.Session, user models.User, isOauth bool) bool {
	now := time.Now()
	if session.ValidUntil < now.Unix() {
		return true
	}
	if session.Expiry < now.Unix() {
		return true
	}
	// Graceful logout: if the user has been away for a while and the hard limit
	// is near, end the session now instead of cutting them off mid-work later
	if (isOauth && session.Expiry < now.Add(gracePeriodOauth).Unix() ||
		!isOauth && session.Expiry < now.Add(gracePeriodNonOauth).Unix()) &&
		user.LastOnline < now.Add(-4*time.Hour).Unix() {
		return true
	}
	return false
}

// CreateSession creates a new session - called after login with correct username / password or other successful authentication method
func CreateSession(w http.ResponseWriter, isOauth bool, OAuthRecheckInterval, userId int, forcedExpiry int64) {
	createSession(w, isOauth, OAuthRecheckInterval, userId, forcedExpiry, "")
}

// CreateSessionForGeneration must only be called after complete local authentication.
func CreateSessionForGeneration(w http.ResponseWriter, userId int, generation string) {
	createSession(w, false, 0, userId, 0, generation)
}

// CreatePasskeySession binds a session to the current public origin and security generation.
func CreatePasskeySession(w http.ResponseWriter, userId int, generation string) {
	origin, _, ok := configuration.PasskeyOrigin()
	if ok {
		createSession(w, false, 0, userId, 0, passkeyGeneration(origin, generation))
	}
}

func passkeyGeneration(origin, generation string) string {
	return "pk-" + helper.Sha256Sum(origin+":"+generation)
}

func cookieGeneration(token string) string {
	generation, _, found := strings.Cut(token, ".")
	if !found {
		return ""
	}
	return generation
}

// GenerationMatches invalidates cookies from before an MFA enrollment, reset or
// recovery-code regeneration, including a concurrent session rotation.
func GenerationMatches(r *http.Request, userId int) bool {
	cookie, err := r.Cookie("session_token")
	if err != nil || cookie.Value == "" {
		return false
	}
	state, err := database.GetTotp(userId)
	if err != nil {
		return false
	}
	generation := cookieGeneration(cookie.Value)
	if generation == state.Generation {
		return true
	}
	origin, _, ok := configuration.PasskeyOrigin()
	return ok && len(state.Passkeys) > 0 && state.PasskeySessionOrigin == origin &&
		generation == passkeyGeneration(origin, state.Generation)
}

func createSession(w http.ResponseWriter, isOauth bool, OAuthRecheckInterval, userId int, forcedExpiry int64, generation string) {
	renewAt := time.Now().Add(renewalTime)
	timeExpiry := time.Now().Add(sessionLifetime)
	timeMaxLife := time.Now().Add(forceLoginAfter)
	if isOauth {
		timeExpiry = time.Now().Add(time.Duration(OAuthRecheckInterval) * time.Hour)
		timeMaxLife = time.Now().Add(time.Duration(OAuthRecheckInterval) * time.Hour)
	}
	if forcedExpiry > 0 {
		forcedExpiryTime := time.Unix(forcedExpiry, 0)
		if timeExpiry.After(forcedExpiryTime) {
			timeExpiry = forcedExpiryTime
		}
		if timeMaxLife.After(forcedExpiryTime) {
			timeMaxLife = forcedExpiryTime
		}
	}

	sessionString := helper.GenerateRandomString(lengthSessionId)
	if generation != "" {
		sessionString = generation + "." + sessionString
	}
	database.SaveSession(helper.Sha256Sum(sessionString), models.Session{
		RenewAt:    renewAt.Unix(),
		ValidUntil: timeExpiry.Unix(),
		Expiry:     timeMaxLife.Unix(),
		UserId:     userId,
	})
	writeSessionCookie(w, sessionString, timeExpiry)
}

// LogoutSession logs out user and deletes session
func LogoutSession(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session_token")
	if err == nil {
		database.DeleteSession(helper.Sha256Sum(cookie.Value))
	}
	writeSessionCookie(w, "", time.Now())
}

// Writes session cookie to browser
func writeSessionCookie(w http.ResponseWriter, sessionString string, expiry time.Time) {
	c := &http.Cookie{
		Name:     "session_token",
		Value:    sessionString,
		Expires:  expiry,
		Path:     "/",
		Secure:   configuration.UsesHttps(),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	http.SetCookie(w, c)
}
