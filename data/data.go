// Package data guarda o histórico usado para iniciar o banco.
package data

import "embed"

//go:embed *.jsonl.gz
var History embed.FS
