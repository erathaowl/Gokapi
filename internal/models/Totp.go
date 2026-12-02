package models

// TotpCredential is private authentication state, separate from user API models.
// Disabled credentials retain their generation to invalidate older sessions.
type TotpCredential struct {
	Revision           string
	Generation         string
	EncryptedSecret    []byte
	LastUsedStep       int64
	RecoveryCodeHashes []string
	EnabledAt          int64
}

func (c TotpCredential) Enabled() bool {
	return len(c.EncryptedSecret) != 0
}
