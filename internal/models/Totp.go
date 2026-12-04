package models

// TotpCredential is the private local authentication state, separate from user API models.
// Passkeys share the revision and security generation with TOTP so that credential
// changes are atomic across both authentication methods.
// Disabled credentials retain their generation to invalidate older sessions.
type TotpCredential struct {
	Revision           string
	Generation         string
	EncryptedSecret    []byte
	LastUsedStep       int64
	RecoveryCodeHashes []string
	EnabledAt          int64
	PasskeyUserHandle  []byte
	PasskeySessionOrigin string
	Passkeys           []PasskeyCredential
	SecurityChangedAt  int64
}

func (c TotpCredential) Enabled() bool {
	return len(c.EncryptedSecret) != 0
}
