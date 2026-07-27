package core

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var embeddedVersion string

// AppVersion is read from VERSION at build time.
var AppVersion = strings.TrimSpace(embeddedVersion)
