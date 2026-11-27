package main

import (
	"github.com/rvneves/andarilho/internal/app"
)

// Modo é como o Andarilho foi invocado.
type Modo int

const (
	ModoGUI         Modo = iota // sem flags de execução: abre a tela
	ModoConsole                 // --rodar ou as flags de execução: roda o fluxo de console
	ModoInformativo             // --versao / --ajuda
)

// decidirModo escolhe o modo. Informativo vence (responde e sai); depois
// Console (qualquer flag que peça execução pelo terminal); senão o padrão do
// build: GUI, ou console quando é o build "apenas modo texto" (padraoTexto).
func decidirModo(o app.Opcoes, rodar, versao, ajuda, padraoTexto bool) Modo {
	switch {
	case versao || ajuda:
		return ModoInformativo
	case rodar || o.Debug || o.ManterLog || o.SemToken:
		return ModoConsole
	case padraoTexto:
		return ModoConsole
	default:
		return ModoGUI
	}
}
