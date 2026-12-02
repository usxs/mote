// Package adminui embeds the self-contained administration console.
package adminui

import "embed"

// FS contains the admin single-page application.
//
//go:embed static
var FS embed.FS
