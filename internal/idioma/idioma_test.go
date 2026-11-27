package idioma

import "testing"

func TestDeLangID(t *testing.T) {
	casos := map[uint16]Idioma{0x16: PT, 0x09: EN, 0x07: EN, 0x0A: EN}
	for id, quer := range casos {
		if got := DeLangID(id); got != quer {
			t.Errorf("DeLangID(%#x) = %q, quero %q", id, got, quer)
		}
	}
}

func TestResolverPrecedencia(t *testing.T) {
	so := func() Idioma { return PT }
	if Resolver("en", "pt", so) != EN {
		t.Fatal("flag deve vencer")
	}
	if Resolver("", "en", so) != EN {
		t.Fatal("config deve vencer o SO")
	}
	if Resolver("", "", so) != PT {
		t.Fatal("cai no SO")
	}
	if Resolver("fr", "", so) != PT {
		t.Fatal("flag invalida ignorada -> SO")
	}
	if Resolver("", "xx", so) != PT {
		t.Fatal("config invalido ignorado -> SO")
	}
}

func TestValida(t *testing.T) {
	for _, s := range []string{"pt", "en"} {
		if !Valida(s) {
			t.Errorf("Valida(%q) devia ser true", s)
		}
	}
	for _, s := range []string{"", "fr", "PT", "en-US"} {
		if Valida(s) {
			t.Errorf("Valida(%q) devia ser false", s)
		}
	}
}
