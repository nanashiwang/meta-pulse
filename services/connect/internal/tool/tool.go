// Package tool describes the read and draft capabilities shared by MCP and the site.
package tool

import "context"

type Args = map[string]any

// Definition is evaluated only after schema validation. Subject is the authenticated
// Answer identity, never a client-supplied tool argument. Empty Scope means public.
type Definition struct {
	Name, Description, Scope string
	Schema                   map[string]any
	Run                      func(ctx context.Context, subject string, args Args) (any, error)
}
