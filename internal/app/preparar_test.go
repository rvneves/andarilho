package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rvneves/andarilho/internal/layout"
)

func TestPrecisaPreparar(t *testing.T) {
	l := layout.Novo(filepath.Join(t.TempDir(), "andarilho.exe"))
	if !PrecisaPreparar(l) {
		t.Fatal("sem binarios deveria precisar preparar")
	}
	// cria claude.exe e bash.exe
	claude := filepath.Join(l.Programas, "claude", "2.1.0", "claude.exe")
	bash := filepath.Join(l.Programas, "git", "bin", "bash.exe")
	for _, p := range []string{claude, bash} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if PrecisaPreparar(l) {
		t.Fatal("com os binarios nao deveria precisar preparar")
	}
	// só claude, sem bash -> precisa
	os.Remove(bash)
	if !PrecisaPreparar(l) {
		t.Fatal("sem bash deveria precisar preparar")
	}
}
