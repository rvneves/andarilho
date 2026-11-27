package versao

import "testing"

func TestTexto(t *testing.T) {
	antigo := Versao
	defer func() { Versao = antigo }()
	Versao = "1.2.3"
	if got, want := Texto(), "Andarilho 1.2.3"; got != want {
		t.Errorf("Texto() = %q, quero %q", got, want)
	}
}
