package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rvneves/andarilho/internal/config"
	"github.com/rvneves/andarilho/internal/idioma"
	"github.com/rvneves/andarilho/internal/layout"
)

func TestIdiomaCmdUsaConfig(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "andarilho.exe")
	l := layout.Novo(exe)
	if err := os.MkdirAll(filepath.Dir(l.Config), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := config.Gravar(l.Config, config.Config{Versao: 1, Idioma: "en"}); err != nil {
		t.Fatal(err)
	}
	soPT := func() idioma.Idioma { return idioma.PT }

	// config "en" vence o SO (pt) quando a flag está vazia.
	if got := idiomaCmd("", exe, true, soPT); got != idioma.EN {
		t.Errorf("sem flag, config=en: got %q, quero en", got)
	}
	// flag vence o config.
	if got := idiomaCmd("pt", exe, true, soPT); got != idioma.PT {
		t.Errorf("flag pt sobre config en: got %q, quero pt", got)
	}
	// sem exe válido: não lê config, cai no SO.
	if got := idiomaCmd("", exe, false, soPT); got != idioma.PT {
		t.Errorf("sem exe: got %q, quero pt (SO)", got)
	}
}
