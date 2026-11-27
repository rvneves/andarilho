package rastro

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

// relogio devolve horários controlados: cada chamada avança passo.
func relogio(inicio time.Time, passo time.Duration) func() time.Time {
	t := inicio
	return func() time.Time { atual := t; t = t.Add(passo); return atual }
}

func TestEtapaRegistraDuracaoEResultado(t *testing.T) {
	var buf bytes.Buffer
	ini := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
	r := Novo(&buf, relogio(ini, 250*time.Millisecond))
	fim := r.Etapa("cofre: abrir")
	fim("ok")
	linhas := strings.Split(strings.TrimSpace(buf.String()), "\n")
	ult := linhas[len(linhas)-1]
	if !strings.Contains(ult, "cofre: abrir") || !strings.Contains(ult, "ok") || !strings.Contains(ult, "250 ms") {
		t.Fatalf("linha da etapa sem nome, resultado ou duração: %q", ult)
	}
}

func TestNotaTemTempoDesdeOInicio(t *testing.T) {
	var buf bytes.Buffer
	ini := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
	r := Novo(&buf, relogio(ini, 1500*time.Millisecond))
	r.Nota("tela", "Testando a rede…")
	if !strings.Contains(buf.String(), "+1.500s") || !strings.Contains(buf.String(), "Testando a rede…") {
		t.Fatalf("nota sem tempo relativo: %q", buf.String())
	}
}

func TestNilNaoFazNada(t *testing.T) {
	var r *Rastro
	r.Nota("x", "y")
	r.Etapa("z")("ok")
	r.Erro("w", errors.New("e"))
	if err := r.Fechar(); err != nil {
		t.Fatal(err)
	}
}

func TestLimparTiraCredenciaisDeURL(t *testing.T) {
	casos := map[string]string{
		"proxyconnect tcp: dial http://joao:segredo@10.0.0.1:8080 falhou": "proxyconnect tcp: dial http://***@10.0.0.1:8080 falhou",
		"http://andarilho:AbC_dEf-123@127.0.0.1:5555":                     "http://***@127.0.0.1:5555",
		"Proxy-Authorization: Basic am9hbzpzZWdyZWRv":                     "Proxy-Authorization: ***",
		"sem nada sensível": "sem nada sensível",
	}
	for in, want := range casos {
		if got := Limpar(in); got != want {
			t.Errorf("Limpar(%q) = %q, quer %q", in, got, want)
		}
	}
}

func TestNotaPassaPorLimpar(t *testing.T) {
	var buf bytes.Buffer
	r := Novo(&buf, time.Now)
	r.Nota("proxy", "http://u:senha@host:1")
	r.Erro("diag", errors.New("dial http://u:senha2@host:1"))
	r.Etapa("x")("http://u:senha3@host:1")
	if strings.Contains(buf.String(), "senha") {
		t.Fatalf("credencial vazou no registro: %q", buf.String())
	}
}

func TestDuracaoLonga(t *testing.T) {
	var buf bytes.Buffer
	r := Novo(&buf, relogio(time.Unix(0, 0), 95*time.Second))
	r.Etapa("git: extrair")("ok")
	if !strings.Contains(buf.String(), "95.0 s") {
		t.Fatalf("duração longa deveria vir em segundos: %q", buf.String())
	}
}
