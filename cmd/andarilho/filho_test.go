package main

import (
	"slices"
	"testing"

	"github.com/rvneves/andarilho/internal/app"
	"github.com/rvneves/andarilho/internal/idioma"
	"golang.org/x/sys/windows"
)

func TestArgsConsole(t *testing.T) {
	got := argsConsole(app.Opcoes{Debug: true}, idioma.EN)
	quer := []string{"--rodar", "--idioma=en", "--debug"}
	if !slices.Equal(got, quer) {
		t.Fatalf("got %v, quero %v", got, quer)
	}
	if a := argsConsole(app.Opcoes{}, idioma.PT); !slices.Equal(a, []string{"--rodar", "--idioma=pt"}) {
		t.Fatalf("got %v", a)
	}
	if a := argsConsole(app.Opcoes{Debug: true, ManterLog: true}, idioma.PT); !slices.Equal(a, []string{"--rodar", "--idioma=pt", "--debug", "--manter-log"}) {
		t.Fatalf("got %v", a)
	}
}

func TestComandoConsoleNovoConsole(t *testing.T) {
	cmd := comandoConsole(`C:\x\andarilho.exe`, app.Opcoes{}, idioma.PT)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&windows.CREATE_NEW_CONSOLE == 0 {
		t.Fatal("deveria nascer em console novo")
	}
	if cmd.Path != `C:\x\andarilho.exe` {
		t.Fatalf("path = %q", cmd.Path)
	}
}
