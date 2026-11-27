package main

import (
	"testing"

	"github.com/rvneves/andarilho/internal/app"
)

func TestDecidirModo(t *testing.T) {
	g := app.Opcoes{}
	casos := []struct {
		o                          app.Opcoes
		rodar, versao, ajuda, texto bool
		quer                       Modo
	}{
		{g, false, false, false, false, ModoGUI},
		{g, true, false, false, false, ModoConsole},                        // --rodar
		{app.Opcoes{Debug: true}, false, false, false, false, ModoConsole}, // --debug roda console
		{app.Opcoes{SemToken: true}, false, false, false, false, ModoConsole},
		{app.Opcoes{ManterLog: true}, false, false, false, false, ModoConsole},
		{g, false, true, false, false, ModoInformativo},                 // --versao
		{g, false, false, true, false, ModoInformativo},                 // --ajuda
		{app.Opcoes{Idioma: "en"}, false, false, false, false, ModoGUI}, // idioma nao dispara console
		{g, false, false, false, true, ModoConsole},                     // build texto: default vira console
		{g, false, true, false, true, ModoInformativo},                  // --versao vence o build texto
	}
	for i, c := range casos {
		if got := decidirModo(c.o, c.rodar, c.versao, c.ajuda, c.texto); got != c.quer {
			t.Errorf("caso %d: got %v, quero %v", i, got, c.quer)
		}
	}
}
