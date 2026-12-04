package totp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/models"
)

var keyMutex sync.Mutex
var ErrStateChanged = errors.New("authentication settings changed; please log in again")

// loadKey never silently replaces a key while enrolled credentials exist.
func loadKey(create bool) ([]byte, error) {
	keyMutex.Lock()
	defer keyMutex.Unlock()

	path := filepath.Join(configuration.GetEnvironment().ConfigDir, "totp.key")
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
			return nil, errors.New("TOTP key must be a regular private file")
		}
		key, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if len(key) != 32 {
			return nil, errors.New("invalid TOTP key length")
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) || !create {
		return nil, err
	}

	for _, user := range database.GetAllUsers() {
		state, err := database.GetTotp(user.Id)
		if err != nil {
			return nil, err
		}
		if state.Enabled() {
			return nil, errors.New("TOTP key is missing while enrolled accounts exist")
		}
	}

	key := randomBytes(32)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	_, err = file.Write(key)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return key, nil
}

// CheckKey verifies that all enrolled accounts can be decrypted before serving requests.
func CheckKey() error {
	var key []byte
	for _, user := range database.GetAllUsers() {
		state, err := database.GetTotp(user.Id)
		if err != nil {
			return err
		}
		if !state.Enabled() {
			continue
		}
		if key == nil {
			key, err = loadKey(false)
			if err != nil {
				return fmt.Errorf("cannot load persistent TOTP key: %w", err)
			}
		}
		if _, err = decryptSecret(key, user.Id, state.EncryptedSecret); err != nil {
			return errors.New("TOTP key does not match enrolled credentials")
		}
	}
	return nil
}

// Verify atomically consumes a TOTP time step or a single-use recovery code.
// The generation remains unchanged when a code is consumed.
func Verify(userId int, generation, code string, now time.Time) (bool, error) {
	state, err := database.GetTotp(userId)
	if err != nil {
		return false, err
	}
	if !state.Enabled() || state.Generation != generation {
		return false, nil
	}
	key, err := loadKey(false)
	if err != nil {
		return false, err
	}
	secret, err := decryptSecret(key, userId, state.EncryptedSecret)
	if err != nil {
		return false, err
	}
	next := state
	if step, ok := matchStep(secret, code, now, state.LastUsedStep); ok {
		next.LastUsedStep = step
	} else if hashes, ok := consumeRecovery(state.RecoveryCodeHashes, code); ok {
		next.RecoveryCodeHashes = hashes
	} else {
		return false, nil
	}
	next.Revision = randomToken()
	return database.CompareAndSwapTotp(userId, state.Revision, next)
}

// Enroll enables MFA only after a correct code from the pending secret.
func Enroll(userId int, generation, secret, code string, now time.Time) (models.TotpCredential, []string, bool, error) {
	state, err := database.GetTotp(userId)
	if err != nil {
		return state, nil, false, err
	}
	if state.Enabled() || state.Generation != generation {
		return state, nil, false, ErrStateChanged
	}
	step, ok := matchStep(secret, code, now, -1)
	if !ok {
		return state, nil, false, nil
	}
	key, err := loadKey(true)
	if err != nil {
		return state, nil, false, err
	}
	encrypted, err := encryptSecret(key, userId, secret)
	if err != nil {
		return state, nil, false, err
	}
	codes, hashes := newRecoveryCodes()
	next := state
	next.EncryptedSecret = encrypted
	next.LastUsedStep = step
	next.RecoveryCodeHashes = hashes
	next.EnabledAt = now.Unix()
	next, err = ChangeSecurityState(userId, state, next)
	return next, codes, err == nil, err
}

// Reset removes the secret and recovery codes but retains a new session generation.
// Callers must authenticate and authorize the operation first.
func Reset(userId int) (models.TotpCredential, error) {
	state, err := database.GetTotp(userId)
	if err != nil || !state.Enabled() {
		return state, err
	}
	next := state
	next.EncryptedSecret = nil
	next.LastUsedStep = 0
	next.RecoveryCodeHashes = nil
	next.EnabledAt = 0
	return ChangeSecurityState(userId, state, next)
}

// Regenerate replaces all recovery codes after caller reauthentication.
func Regenerate(userId int) (models.TotpCredential, []string, error) {
	state, err := database.GetTotp(userId)
	if err != nil {
		return state, nil, err
	}
	if !state.Enabled() {
		return state, nil, ErrStateChanged
	}
	codes, hashes := newRecoveryCodes()
	next := state
	next.RecoveryCodeHashes = hashes
	next, err = ChangeSecurityState(userId, state, next)
	return next, codes, err
}

// ChangeSecurityState atomically changes local authentication state and revokes
// sessions and temporary API tokens. Callers must hold the user lock.
func ChangeSecurityState(userId int, previous, next models.TotpCredential) (models.TotpCredential, error) {
	next.Generation = randomToken()
	next.SecurityChangedAt = time.Now().UnixNano()
	next.Revision = randomToken()
	ok, err := database.CompareAndSwapTotp(userId, previous.Revision, next)
	if err != nil {
		return previous, err
	}
	if !ok {
		return previous, ErrStateChanged
	}
	RevokeAccess(userId)
	return next, nil
}

func RevokeAccess(userId int) {
	database.DeleteAllSessionsByUser(userId)
	for _, key := range database.GetAllApiKeys() {
		if key.UserId == userId && key.IsSystemKey && key.UploadRequestId == "" && key.Expiry > 0 {
			database.DeleteApiKey(key.Id)
		}
	}
}
