// Package providerfiles ships the agent tools reeve works with, one folder
// each; internal/provider loads them.
package providerfiles

import "embed"

//go:embed */provider.yaml
var FS embed.FS
