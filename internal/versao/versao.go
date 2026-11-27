// Package versao guarda a versão do Andarilho, injetada em tempo de build.
package versao

// Versao é sobrescrita por -ldflags "-X github.com/rvneves/andarilho/internal/versao.Versao=<v>".
var Versao = "0.0.0-dev"

// Texto devolve a versão em forma legível.
func Texto() string {
	return "Andarilho " + Versao
}
