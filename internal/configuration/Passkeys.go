package configuration

import (
	"net"
	"net/url"
	"strings"

	"github.com/forceu/gokapi/internal/models"
)

// PasskeyOrigin returns the trusted origin and RP ID from the configured public URL.
// Never derive these values from Host or forwarded request headers.
func PasskeyOrigin() (string, string, bool) {
	config := Get()
	if config.Authentication.Method != models.AuthenticationInternal {
		return "", "", false
	}
	u, err := url.Parse(config.ServerUrl)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil ||
		u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", "", false
	}
	host := strings.ToLower(u.Hostname())
	if net.ParseIP(host) != nil || strings.HasSuffix(host, ".") || !GetEnvironment().PasskeyEnabled {
		return "", "", false
	}
	origin := "https://" + host
	if port := u.Port(); port != "" && port != "443" {
		origin += ":" + port
	}
	return origin, host, true
}

// PasskeysAvailable reports whether native passkeys can be used.
func PasskeysAvailable() bool {
	_, _, ok := PasskeyOrigin()
	return ok
}
