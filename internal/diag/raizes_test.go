package diag

import "testing"

// Guarda: um bundle vazio marcaria toda rede como inspecionada (falso
// positivo de segurança). Garante que o PEM embutido tem muitas CAs.
func TestRaizesPublicasTemMuitasCAs(t *testing.T) {
	p := RaizesPublicas()
	if p == nil {
		t.Fatal("RaizesPublicas() nil")
	}
	if n := len(p.Subjects()); n < 50 {
		t.Fatalf("poucas CAs no bundle embutido: %d", n)
	}
}
