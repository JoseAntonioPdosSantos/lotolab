// Package data guarda o histórico usado para iniciar o banco.
package data

import _ "embed"

//go:embed resultados.csv
var Results string
