// Package web embeds the built frontend: docs/architecture/contract.md §9.
package web

import "embed"

// "all:" also takes dist/.gitkeep, without which the package does not build before the frontend is built.
//
//go:embed all:dist
var Dist embed.FS
