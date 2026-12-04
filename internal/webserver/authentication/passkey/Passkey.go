package passkey

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const Lifetime = 5 * time.Minute
const MaxCredentials = 20

var ErrInvalid = errors.New("invalid or expired passkey request")
var enrollmentMutex sync.Mutex

// RelyingParty uses only the configured public URL.
func RelyingParty() (*webauthn.WebAuthn, error) {
	origin, rpID, ok := configuration.PasskeyOrigin()
	if !ok {
		return nil, ErrInvalid
	}
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: Lifetime, TimeoutUVD: Lifetime}
	return webauthn.New(&webauthn.Config{
		RPID: rpID, RPDisplayName: configuration.Get().PublicName,
		RPOrigins: []string{origin},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey: protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
}

// User is the WebAuthn view of a local account, with credentials for the current RP.
type User struct {
	Account models.User
	State models.TotpCredential
	Handle []byte
	Credentials []webauthn.Credential
}

func (u User) WebAuthnID() []byte { return u.Handle }
func (u User) WebAuthnName() string { return u.Account.Name }
func (u User) WebAuthnDisplayName() string { return u.Account.Name }
func (u User) WebAuthnCredentials() []webauthn.Credential { return u.Credentials }

// A random 32-byte suffix makes the handle specific to this account's lifetime,
// while the non-secret database ID permits a single indexed user lookup.
func NewHandle(userID int) []byte {
	handle := make([]byte, 40)
	binary.BigEndian.PutUint64(handle, uint64(userID))
	if _, err := rand.Read(handle[8:]); err != nil {
		panic(err)
	}
	return handle
}

func UserID(handle []byte) (int, bool) {
	if len(handle) != 40 {
		return 0, false
	}
	id := binary.BigEndian.Uint64(handle)
	result := int(id)
	return result, result > 0 && uint64(result) == id
}

func CredentialID(id []byte) string { return base64.RawURLEncoding.EncodeToString(id) }

func NewUser(account models.User, state models.TotpCredential, handle []byte, rpID string) (User, error) {
	id, ok := UserID(handle)
	if !ok || id != account.Id || (len(state.PasskeyUserHandle) != 0 && !bytes.Equal(state.PasskeyUserHandle, handle)) {
		return User{}, ErrInvalid
	}
	u := User{Account: account, State: state, Handle: handle}
	for _, entry := range state.Passkeys {
		if entry.RPID != rpID {
			continue
		}
		var credential webauthn.Credential
		if err := json.Unmarshal(entry.Data, &credential); err != nil || len(credential.PublicKey) == 0 ||
			len(credential.ID) == 0 || CredentialID(credential.ID) != entry.ID {
			return User{}, ErrInvalid
		}
		u.Credentials = append(u.Credentials, credential)
	}
	return u, nil
}

func ValidName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 80
}

func newRevision() string {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil { panic(err) }
	return hex.EncodeToString(token[:])
}

// Register saves only a verified credential. All callers hold the account lock.
// Serialize enrollments to enforce credential ID uniqueness across accounts.
func Register(u User, rpID, name string, credential *webauthn.Credential) (models.TotpCredential, error) {
	state := u.State
	if credential == nil || !ValidName(name) || len(state.Passkeys) >= MaxCredentials ||
		len(credential.ID) == 0 || len(credential.PublicKey) == 0 {
		return state, ErrInvalid
	}
	enrollmentMutex.Lock()
	defer enrollmentMutex.Unlock()
	id := CredentialID(credential.ID)
	for _, account := range database.GetAllUsers() {
		existing, err := database.GetTotp(account.Id)
		if err != nil { return state, err }
		for _, record := range existing.Passkeys {
			if record.ID == id { return state, ErrInvalid }
		}
	}
	data, err := json.Marshal(credential)
	if err != nil { return state, err }
	next := state
	next.PasskeyUserHandle = u.Handle
	origin, currentRP, available := configuration.PasskeyOrigin()
	if !available || currentRP != rpID { return state, ErrInvalid }
	next.PasskeySessionOrigin = origin
	next.Passkeys = append(next.Passkeys, models.PasskeyCredential{
		ID: id, RPID: rpID, Name: strings.TrimSpace(name), Data: data, CreatedAt: time.Now().Unix(),
	})
	return totp.ChangeSecurityState(u.Account.Id, state, next)
}

// RecordLogin persists the library's updated credential atomically, before issuing a session.
func RecordLogin(u User, rpID string, credential *webauthn.Credential) error {
	if credential == nil || (credential.Authenticator.CloneWarning && !credential.Flags.BackupEligible) {
		return ErrInvalid
	}
	next := u.State
	for i, entry := range next.Passkeys {
		if entry.ID != CredentialID(credential.ID) || entry.RPID != rpID { continue }
		data, err := json.Marshal(credential)
		if err != nil { return err }
		next.Passkeys[i].Data = data
		next.Passkeys[i].LastUsedAt = time.Now().Unix()
		next.Revision = newRevision()
		ok, err := database.CompareAndSwapTotp(u.Account.Id, u.State.Revision, next)
		if err != nil { return err }
		if !ok { return totp.ErrStateChanged }
		return nil
	}
	return ErrInvalid
}

func Rename(userID int, state models.TotpCredential, id, name string) error {
	if !ValidName(name) { return ErrInvalid }
	next := state
	for i, record := range next.Passkeys {
		if record.ID != id { continue }
		next.Passkeys[i].Name = strings.TrimSpace(name)
		next.Revision = newRevision()
		ok, err := database.CompareAndSwapTotp(userID, state.Revision, next)
		if err != nil { return err }
		if !ok { return totp.ErrStateChanged }
		return nil
	}
	return ErrInvalid
}

func Remove(userID int, state models.TotpCredential, id string) (models.TotpCredential, error) {
	next := state
	for i, record := range next.Passkeys {
		if record.ID == id {
			next.Passkeys = append(next.Passkeys[:i:i], next.Passkeys[i+1:]...)
			return totp.ChangeSecurityState(userID, state, next)
		}
	}
	return state, ErrInvalid
}

// ReconcileOrigin runs before the server starts, so disabling or changing the
// public origin permanently invalidates old passkey sessions even if reverted.
func ReconcileOrigin() error {
	origin, _, _ := configuration.PasskeyOrigin()
	for _, account := range database.GetAllUsers() {
		state, err := database.GetTotp(account.Id)
		if err != nil { return err }
		if len(state.Passkeys) == 0 || state.PasskeySessionOrigin == origin { continue }
		next := state
		next.PasskeySessionOrigin = origin
		if _, err := totp.ChangeSecurityState(account.Id, state, next); err != nil { return err }
	}
	return nil
}

// Reset removes all credentials while preserving the TOTP configuration.
func Reset(userID int) (models.TotpCredential, error) {
	state, err := database.GetTotp(userID)
	if err != nil { return state, err }
	next := state
	next.Passkeys = nil
	return totp.ChangeSecurityState(userID, state, next)
}
