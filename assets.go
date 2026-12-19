// Package drevk embeds the canonical scenario fixtures into the compiled
// binaries so installed copies of the drevk CLI can list and rehearse
// scenarios without a repository checkout. The scenarios/ directory remains
// the single source of truth; this file only embeds it.
package drevk

import "embed"

// Scenarios contains the canonical scenario manifests and case fixtures.
//
//go:embed scenarios
var Scenarios embed.FS
