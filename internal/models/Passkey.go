package models

import "encoding/json"

// PasskeyCredential stores the complete WebAuthn credential record.
type PasskeyCredential struct {
	ID         string
	RPID       string
	Name       string
	Data       json.RawMessage
	CreatedAt  int64
	LastUsedAt int64
}
