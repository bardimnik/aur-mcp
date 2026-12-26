//go:build tools

// Package tools pins the CI tool dependencies so that Dependabot can
// update their versions in go.mod alongside the module's own dependencies.
package tools

import (
	_ "github.com/zricethezav/gitleaks/v8"
	_ "golang.org/x/vuln/cmd/govulncheck"
	_ "honnef.co/go/tools/cmd/staticcheck"
)
