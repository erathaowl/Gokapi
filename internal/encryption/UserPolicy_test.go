package encryption

import (
	"testing"

	"github.com/forceu/gokapi/internal/models"
)

func TestUserEncryptionPolicy(t *testing.T) {
	for global := NoEncryption; global <= EndToEndEncryption; global++ {
		for _, mode := range []models.UserEncryptionMode{models.EncryptionInherit, models.EncryptionPlain, models.EncryptionE2EE, 99} {
			user := models.User{EncryptionMode: mode}
			supported := mode == models.EncryptionInherit || (mode.Valid() && (global == NoEncryption || global == EndToEndEncryption))
			if UserPolicySupported(mode, global) != supported {
				t.Fatalf("wrong support for %d/%d", global, mode)
			}
			for _, encrypted := range []bool{false, true} {
				want := supported && (mode == models.EncryptionInherit || (mode == models.EncryptionE2EE) == encrypted)
				if UserUploadAllowed(user, global, encrypted) != want {
					t.Fatalf("wrong upload decision for %d/%d/%v", global, mode, encrypted)
				}
			}
			want := global
			if mode == models.EncryptionPlain {
				want = NoEncryption
			} else if mode == models.EncryptionE2EE {
				want = EndToEndEncryption
			}
			if UserEncryptionLevel(user, global) != want {
				t.Fatalf("wrong effective level for %d/%d", global, mode)
			}
		}
	}
}
