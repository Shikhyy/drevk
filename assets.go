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

// Schemas contains the JSON schemas used to validate dataset plans and
// training records, so `drevk dataset validate` also works from an installed
// binary outside a repository checkout.
//
//go:embed schemas
var Schemas embed.FS
