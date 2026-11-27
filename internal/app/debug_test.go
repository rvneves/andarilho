package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/rastro"
)

func comRastroEmMemoria(c *cenario) *bytes.Buffer {
	var buf bytes.Buffer
	c.d.Rastro = rastro.Novo(&buf, time.Now)
	return &buf
}

func comRastroEmArquivo(t *testing.T, c *cenario) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "debug.txt")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	c.d.Rastro = rastro.Novo(f, time.Now)
	c.d.ArquivoRastro = p
	return p
}

func TestDebugRegistraAsEtapas(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "n\n")
	buf := comRastroEmMemoria(c)
	if cod := c.rodar(); cod != SaidaOK {
		t.Fatalf("código %d\n%s", cod, c.saida)
	}
	for _, e := range []string{
		"inicio: trava", "inicio: preferências", "primeira vez", "cofre: abrir",
		"rede: diagnóstico", "programas: preparar", "proxy local: abrir",
		"claude: sessão", "encerrar", "tela: ", "pergunta: ",
	} {
		if !strings.Contains(buf.String(), e) {
			t.Errorf("faltou %q no registro:\n%s", e, buf.String())
		}
	}
}

func TestDebugSemSenhaNemToken(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "s\n")
	c.senhas = []string{"segredo-xyz-123"}
	buf := comRastroEmMemoria(c)
	if cod := c.rodar(); cod != SaidaOK {
		t.Fatalf("código %d\n%s", cod, c.saida)
	}
	var token string
	for _, kv := range c.amb {
		if strings.HasPrefix(kv, "HTTPS_PROXY=") {
			u := strings.TrimPrefix(kv, "HTTPS_PROXY=")
			if i, j := strings.Index(u, ":"), strings.Index(u, "@"); j > 0 {
				token = u[strings.Index(u[i+1:], ":")+i+2 : j]
			}
		}
	}
	if token == "" {
		t.Fatal("não achei o token no ambiente")
	}
	for _, segredo := range []string{"segredo-xyz-123", token} {
		if strings.Contains(buf.String(), segredo) {
			t.Fatalf("segredo %q no registro:\n%s", segredo, buf.String())
		}
	}
}

func TestDebugModoSessaoApagaRegistro(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "n\n")
	p := comRastroEmArquivo(t, c)
	if cod := c.rodar(); cod != SaidaOK {
		t.Fatalf("código %d\n%s", cod, c.saida)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("registro ficou no disco em modo sessão (err=%v)", err)
	}
	if !strings.Contains(c.saida.String(), "--manter-log") {
		t.Fatalf("não avisou que apagou:\n%s", c.saida)
	}
}

func TestDebugModoSessaoManterLog(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "n\n")
	p := comRastroEmArquivo(t, c)
	c.d.ManterRastro = true
	if cod := c.rodar(); cod != SaidaOK {
		t.Fatalf("código %d\n%s", cod, c.saida)
	}
	b, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(b), "encerrar") {
		t.Fatalf("registro não guardado até o fim (err=%v):\n%s", err, b)
	}
	if !strings.Contains(c.saida.String(), p) {
		t.Fatalf("não disse onde está o registro:\n%s", c.saida)
	}
}

func TestDebugPendriveGuardaRegistro(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "n\n")
	p := comRastroEmArquivo(t, c)
	if cod := c.rodar(); cod != SaidaOK {
		t.Fatalf("código %d\n%s", cod, c.saida)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("registro sumiu no pendrive: %v", err)
	}
}
