// Package web contém a interface já compilada.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
