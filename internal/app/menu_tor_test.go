package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rvneves/andarilho/internal/diag"
	"github.com/rvneves/andarilho/internal/layout"
)

// criarCredencial simula um Claude Code já logado (credencial no perfil),
// para o caminho Tor não recusar o login. Roda no momento do diagnóstico,
// depois de o perfil ser criado e antes do abrirClaude.
func criarCredencial(c *cenario) {
	os.MkdirAll(c.d.Layout.Perfil, 0o755)
	os.WriteFile(filepath.Join(c.d.Layout.Perfil, ".credentials.json"), []byte("{}"), 0o644)
}

func semCaminho(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
	return diag.Candidato{}, []diag.Resultado{{Caminho: "direto", Etapa: diag.EtapaTCP}}, false
}

func bloqueado(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
	return diag.Candidato{}, []diag.Resultado{{Caminho: "direto", Etapa: diag.EtapaBloqueado, Bloqueado: true}}, false
}

func TestMenuOfereceTorEConecta(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "n\n2\n") // senha=n, menu=2 (Tor)
	c.diagRes = semCaminho
	c.aoDiag = func() { criarCredencial(c) } // já logado: não recusa
	c.d.AbrirTor = func(context.Context, bool) (string, string, func(), error) {
		return "127.0.0.1:9999", "obfs4", func() {}, nil
	}
	cod := c.rodar()
	if !c.usouDiscadorSOCKS5 {
		t.Fatal("proxy local deveria discar pelo SOCKS do Tor")
	}
	if !c.somenteLocalRecebido {
		t.Fatal("sobre Tor, Garantir deveria rodar em modo so-local")
	}
	if cod != SaidaOK {
		t.Fatalf("codigo %d\n%s", cod, c.saida)
	}
}

func TestTorSemCredencialRecusaLogin(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "n\n2\n\n") // senha=n, menu=2, login? Enter=N
	c.diagRes = semCaminho
	c.d.AbrirTor = func(context.Context, bool) (string, string, func(), error) {
		return "127.0.0.1:9999", "obfs4", func() {}, nil
	}
	c.rodar()
	if c.rodou {
		t.Fatal("não deveria abrir o Claude: login novo em rede insegura ficaria exposto")
	}
	if !strings.Contains(c.saida.String(), "não é segura para o login") {
		t.Fatalf("faltou o aviso de login inseguro:\n%s", c.saida)
	}
}

func bloqueadoEInspecionado(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
	return diag.Candidato{}, []diag.Resultado{{Caminho: "direto", Etapa: diag.EtapaBloqueado, Bloqueado: true, Inspecionada: true, EmissorCert: "CA-Corporativa"}}, false
}

func TestInspecaoAvisadaMesmoEmRedeBloqueada(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "n\n0\n")
	c.diagRes = bloqueadoEInspecionado
	c.rodar()
	if !strings.Contains(c.saida.String(), "abre as conexões seguras") {
		t.Fatalf("faltou o aviso de inspecao de HTTPS:\n%s", c.saida)
	}
}

func TestBloqueioInstitucionalApareceNoMenu(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "n\n0\n") // senha=n, menu=0 (sair)
	c.diagRes = bloqueado
	c.rodar()
	if !strings.Contains(c.saida.String(), "bloqueia o acesso ao Claude") {
		t.Fatalf("faltou a frase de bloqueio:\n%s", c.saida)
	}
}
