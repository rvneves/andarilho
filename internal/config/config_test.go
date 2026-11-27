package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigIdiomaRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if err := Gravar(p, Config{Versao: 1, Idioma: "en"}); err != nil {
		t.Fatal(err)
	}
	c, ok, err := Ler(p)
	if err != nil || !ok || c.Idioma != "en" {
		t.Fatalf("c=%+v ok=%v err=%v", c, ok, err)
	}
}

func TestConfigSemIdioma(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, []byte(`{"versao":1,"protegido":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, _, err := Ler(p)
	if err != nil || c.Idioma != "" {
		t.Fatalf("c=%+v err=%v", c, err)
	}
}

func TestLerInexistente(t *testing.T) {
	c, existia, err := Ler(filepath.Join(t.TempDir(), "config.json"))
	if err != nil || existia {
		t.Fatalf("esperava (false, nil), veio existia=%v err=%v", existia, err)
	}
	if c.Protegido || c.ModoSessao {
		t.Fatalf("config zerada esperada: %+v", c)
	}
}

func TestGravarLer(t *testing.T) {
	cam := filepath.Join(t.TempDir(), "config.json")
	quer := Config{Versao: 1, Protegido: true, AvisoPendriveVisto: true, ModoSessao: true}
	if err := Gravar(cam, quer); err != nil {
		t.Fatal(err)
	}
	// regravar sobre arquivo existente
	if err := Gravar(cam, quer); err != nil {
		t.Fatal(err)
	}
	got, existia, err := Ler(cam)
	if err != nil || !existia {
		t.Fatalf("existia=%v err=%v", existia, err)
	}
	if got != quer {
		t.Fatalf("got %+v quer %+v", got, quer)
	}
}

func TestTravarDuasVezes(t *testing.T) {
	cam := filepath.Join(t.TempDir(), "andarilho.lock")
	liberar, err := Travar(cam)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Travar(cam); !errors.Is(err, ErrJaAberto) {
		t.Fatalf("esperava ErrJaAberto, veio %v", err)
	}
	liberar()
	liberar2, err := Travar(cam)
	if err != nil {
		t.Fatalf("terceira chamada: %v", err)
	}
	liberar2()
}
