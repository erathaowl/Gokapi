package gokapi

import (
	_ "embed"
	"strings"
)

//go:embed FORK_VERSION
var forkVersion string

// ForkVersion returns the version of this fork embedded at build time.
func ForkVersion() string {
	return strings.TrimSpace(forkVersion)
}
