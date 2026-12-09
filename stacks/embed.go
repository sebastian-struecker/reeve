// Package stackfiles embeds the shipped stacks; internal/stacks loads them.
package stackfiles

import "embed"

//go:embed */stack.yaml
var FS embed.FS
