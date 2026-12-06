package web

import "embed"

// DistFS embeds the built Vite frontend assets from web/dist.
//
//go:embed all:dist
var DistFS embed.FS
