package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/proxy"
)

func criarBinariosLocais(t *testing.T, l layout.Layout) {
	t.Helper()
	for _, p := range []string{
		filepath.Join(l.Programas, "claude", "1.0.0", "claude.exe"),
		filepath.Join(l.Programas, "git", "bin", "bash.exe"),
	} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGarantirLocalComBinariosDevolve(t *testing.T) {
	l := layout.Novo(filepath.Join(t.TempDir(), "a.exe"))
	criarBinariosLocais(t, l)
	exe, bash, err := garantirReal(context.Background(), l, proxy.Direto{}, func(string) bool { return false }, func(string) {}, nil, true, textosPT())
	if err != nil {
		t.Fatal(err)
	}
	if exe == "" || bash == "" {
		t.Fatalf("deveria devolver binarios locais: exe=%q bash=%q", exe, bash)
	}
}

func TestGarantirLocalSemBinariosPedePreparo(t *testing.T) {
	l := layout.Novo(filepath.Join(t.TempDir(), "a.exe"))
	_, _, err := garantirReal(context.Background(), l, proxy.Direto{}, func(string) bool { return false }, func(string) {}, nil, true, textosPT())
	if !errors.Is(err, ErrPrecisaPreparar) {
		t.Fatalf("esperava ErrPrecisaPreparar, veio %v", err)
	}
}

func TestSobreTorSemBinariosAvisaPreparo(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "n\n")
	c.garantir = func() (string, string, error) { return "", "", ErrPrecisaPreparar }
	cod := c.rodar()
	if cod == SaidaOK {
		t.Fatal("nao deveria abrir o Claude sem binarios")
	}
	if !strings.Contains(c.saida.String(), "Prepare") {
		t.Fatalf("faltou aviso de preparo:\n%s", c.saida)
	}
}
