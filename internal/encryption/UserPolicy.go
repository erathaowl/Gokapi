package encryption

import (
	"sync"

	"github.com/forceu/gokapi/internal/models"
)

// PolicyMutex coordinates policy changes with uploads and file mutations.
// Concurrent uploads take a read lock; policy changes take the write lock.
var PolicyMutex sync.RWMutex

// UserPolicySupported restricts explicit policies to global modes that do not
// use server-side encryption. Inherit preserves the original behaviour.
func UserPolicySupported(mode models.UserEncryptionMode, global int) bool {
	return mode.Valid() && (mode == models.EncryptionInherit || global == NoEncryption || global == EndToEndEncryption)
}

// UserEncryptionLevel returns the effective level for the browser uploader.
func UserEncryptionLevel(user models.User, global int) int {
	switch user.EncryptionMode {
	case models.EncryptionPlain:
		return NoEncryption
	case models.EncryptionE2EE:
		return EndToEndEncryption
	default:
		return global
	}
}

// UserUploadAllowed prevents explicit policies from silently falling back to
// plaintext. Inherited accounts retain the legacy API upload behaviour.
func UserUploadAllowed(user models.User, global int, encrypted bool) bool {
	if !UserPolicySupported(user.EncryptionMode, global) {
		return false
	}
	switch user.EncryptionMode {
	case models.EncryptionPlain:
		return !encrypted
	case models.EncryptionE2EE:
		return encrypted
	default:
		return true
	}
}
