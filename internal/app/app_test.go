package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rvneves/andarilho/internal/baixar"
	"github.com/rvneves/andarilho/internal/cofre"
	"github.com/rvneves/andarilho/internal/config"
	"github.com/rvneves/andarilho/internal/diag"
	"github.com/rvneves/andarilho/internal/idioma"
	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/proxy"
)

// discadorFalso nunca e usado para discar de verdade nos testes.
type discadorFalso struct{}

func (discadorFalso) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, errors.New("discadorFalso")
}

// cenario monta Deps falsos numa pasta temporaria.
type cenario struct {
	t        *testing.T
	d        Deps
	saida    *bytes.Buffer
	senhas   []string // devolvidas em ordem; a ultima se repete
	pedidas  int      // quantas vezes Senha foi chamada
	diags    []*diag.Login
	rodou    bool
	amb      []string
	aoRodar  func() // simula o Claude escrevendo no perfil
	aoDiag   func() // inspeciona o estado no momento do diagnostico
	diagRes  func(n int, login *diag.Login) (diag.Candidato, []diag.Resultado, bool)
	garantir func() (string, string, error)
	// perguntar e o que Rodar passou a Garantir (pergunta da atualizacao)
	perguntar            func(prompt string) bool
	somenteLocalRecebido bool
	usouDiscadorSOCKS5   bool
}

func novoCenario(t *testing.T, local layout.Local, entrada string) *cenario {
	t.Helper()
	dir := t.TempDir()
	c := &cenario{t: t, saida: &bytes.Buffer{}}
	l := layout.Novo(filepath.Join(dir, "andarilho.exe"))
	bash := filepath.Join(l.Programas, "git", "bin", "bash.exe")
	exe := filepath.Join(l.Programas, "claude", "1.0.0", "claude.exe")
	c.garantir = func() (string, string, error) {
		for _, p := range []string{bash, exe} {
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, nil, 0o644)
		}
		return exe, bash, nil
	}
	c.diagRes = func(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		return diag.Candidato{Nome: "direto", Discador: discadorFalso{}},
			[]diag.Resultado{{Caminho: "direto", Etapa: diag.EtapaOK}}, true
	}
	c.d = Deps{
		Layout:     l,
		Idioma:     "pt",
		Local:      local,
		Entrada:    strings.NewReader(entrada),
		Saida:      c.saida,
		PerfilReal: filepath.Join(dir, "perfil-real-inexistente"),
		Senha: func(string) ([]byte, error) {
			c.pedidas++
			if len(c.senhas) == 0 {
				return nil, errors.New("sem senha roteirizada")
			}
			s := c.senhas[0]
			if len(c.senhas) > 1 {
				c.senhas = c.senhas[1:]
			}
			return []byte(s), nil
		},
		Diagnosticar: func(_ context.Context, perfil string, login *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
			c.diags = append(c.diags, login)
			if c.aoDiag != nil {
				c.aoDiag()
			}
			return c.diagRes(len(c.diags), login)
		},
		Garantir: func(_ context.Context, d proxy.Discador, somenteLocal bool, perguntar func(string) bool) (string, string, error) {
			if d == nil {
				t.Error("Garantir sem discador")
			}
			c.somenteLocalRecebido = somenteLocal
			c.perguntar = perguntar
			return c.garantir()
		},
		IniciarProxy: func(d proxy.Discador) (*proxy.Servidor, error) {
			if _, ok := d.(proxy.SOCKS5); ok {
				c.usouDiscadorSOCKS5 = true
			}
			return proxy.IniciarCom(d, proxy.Opcoes{Token: proxy.NovoToken()})
		},
		Rodar: func(exe string, amb []string) (int, error) {
			c.rodou = true
			c.amb = amb
			if c.aoRodar != nil {
				c.aoRodar()
			}
			return 0, nil
		},
	}
	return c
}

func (c *cenario) rodar() int {
	c.t.Helper()
	return Rodar(context.Background(), c.d)
}

func (c *cenario) gravarConfig(cfg config.Config) {
	c.t.Helper()
	if err := config.Gravar(c.d.Layout.Config, cfg); err != nil {
		c.t.Fatal(err)
	}
}

// criarCofre fecha um perfil com os arquivos dados e a senha.
func (c *cenario) criarCofre(senha string, arquivos map[string]string) {
	c.t.Helper()
	escrever(c.t, c.d.Layout.Perfil, arquivos)
	if err := cofre.Fechar(c.d.Layout.Perfil, c.d.Layout.Cofre, []byte(senha)); err != nil {
		c.t.Fatal(err)
	}
}

func escrever(t *testing.T, base string, arquivos map[string]string) {
	t.Helper()
	for nome, conteudo := range arquivos {
		p := filepath.Join(base, nome)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(conteudo), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func vaziaOuAusente(t *testing.T, pasta string) {
	t.Helper()
	aberta, err := cofre.PastaAberta(pasta)
	if err != nil {
		t.Fatal(err)
	}
	if aberta {
		ents, _ := os.ReadDir(pasta)
		t.Fatalf("%s devia estar vazia, tem %d entradas", pasta, len(ents))
	}
}

// conteudoDoCofre abre o cofre numa pasta temporaria e le um arquivo.
func conteudoDoCofre(t *testing.T, arq, senha, nome string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "aberto")
	if err := cofre.Abrir(arq, dst, []byte(senha)); err != nil {
		t.Fatalf("abrir cofre: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dst, nome))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func lerConfig(t *testing.T, caminho string) config.Config {
	t.Helper()
	cfg, existe, err := config.Ler(caminho)
	if err != nil || !existe {
		t.Fatalf("config: existe=%v err=%v", existe, err)
	}
	return cfg
}

func TestPrimeiraVezDiscoSemSenhaModoSessao(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "\n")
	l := c.d.Layout
	c.aoRodar = func() {
		escrever(t, l.Perfil, map[string]string{".credentials.json": "token"})
		escrever(t, filepath.Join(l.Dados, "home"), map[string]string{"x.txt": "x"})
		escrever(t, l.Temp, map[string]string{"t.tmp": "t"})
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	cfg := lerConfig(t, l.Config)
	if !cfg.ModoSessao || cfg.Protegido {
		t.Fatalf("config = %+v, esperado ModoSessao", cfg)
	}
	if !c.rodou {
		t.Fatal("Claude nao rodou")
	}
	vaziaOuAusente(t, l.Perfil)
	vaziaOuAusente(t, filepath.Join(l.Dados, "home"))
	vaziaOuAusente(t, l.Temp)
	if _, err := os.Stat(l.Cofre); err == nil {
		t.Fatal("modo sessao nao cria cofre")
	}
	if c.pedidas != 0 {
		t.Fatal("pediu senha sem proteger")
	}
	if !strings.Contains(c.saida.String(), "disco desta máquina") {
		t.Fatalf("saida sem o local: %s", c.saida)
	}
}

func TestPrimeiraVezPendriveSemSenha(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "n\n")
	l := c.d.Layout
	c.aoRodar = func() { escrever(t, l.Perfil, map[string]string{"a": "1"}) }
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	cfg := lerConfig(t, l.Config)
	if cfg.ModoSessao || cfg.Protegido || !cfg.AvisoPendriveVisto {
		t.Fatalf("config = %+v", cfg)
	}
	if _, err := os.Stat(filepath.Join(l.Perfil, "a")); err != nil {
		t.Fatal("pendrive sem senha guarda o perfil aberto")
	}
	if !strings.Contains(c.saida.String(), "Estou num pendrive") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestPrimeiraVezPendriveComSenha(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "s\n")
	c.senhas = []string{"senha boa"}
	l := c.d.Layout
	c.aoRodar = func() { escrever(t, l.Perfil, map[string]string{".credentials.json": "token"}) }
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if c.pedidas != 2 {
		t.Fatalf("senha pedida %d vezes, esperado 2 (digitar e repetir)", c.pedidas)
	}
	if !lerConfig(t, l.Config).Protegido {
		t.Fatal("config sem Protegido")
	}
	vaziaOuAusente(t, l.Perfil)
	if got := conteudoDoCofre(t, l.Cofre, "senha boa", ".credentials.json"); got != "token" {
		t.Fatalf("cofre tem %q", got)
	}
	if !strings.Contains(c.saida.String(), "não há como recuperar") {
		t.Fatalf("faltou o aviso de recuperacao: %s", c.saida)
	}
}

func TestSenhasDiferentesNaCriacao(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "s\n")
	c.senhas = []string{"um", "dois", "tres", "tres"}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if !strings.Contains(c.saida.String(), "não conferem") {
		t.Fatalf("saida: %s", c.saida)
	}
	if err := cofre.ConferirSenha(c.d.Layout.Cofre, []byte("tres")); err != nil {
		t.Fatalf("cofre nao abre com a senha que conferiu: %v", err)
	}
}

func TestSenhaErradaTresVezes(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	antes, _ := os.ReadFile(l.Cofre)
	c.senhas = []string{"errada"}
	if cod := c.rodar(); cod != 1 {
		t.Fatalf("codigo %d, esperado 1; saida:\n%s", cod, c.saida)
	}
	if c.pedidas != 3 {
		t.Fatalf("senha pedida %d vezes", c.pedidas)
	}
	if len(c.diags) != 0 || c.rodou {
		t.Fatal("seguiu depois da senha errada")
	}
	depois, _ := os.ReadFile(l.Cofre)
	if !bytes.Equal(antes, depois) {
		t.Fatal("cofre alterado")
	}
	vaziaOuAusente(t, l.Perfil)
}

func TestSenhaCertaAbreEFecha(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	c.senhas = []string{"errada", "certa"}
	c.aoRodar = func() {
		b, err := os.ReadFile(filepath.Join(l.Perfil, "a"))
		if err != nil || string(b) != "1" {
			t.Errorf("perfil nao aberto: %q %v", b, err)
		}
		escrever(t, l.Perfil, map[string]string{"a": "2"})
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	vaziaOuAusente(t, l.Perfil)
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "2" {
		t.Fatalf("cofre tem %q", got)
	}
}

func TestSemCaminho(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "0\n")
	c.gravarConfig(config.Config{Versao: 1})
	r := diag.Resultado{Caminho: "direto", Alvo: diag.Alvo, Etapa: diag.EtapaTCP}
	c.diagRes = func(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		return diag.Candidato{}, []diag.Resultado{r}, false
	}
	if cod := c.rodar(); cod != 2 {
		t.Fatalf("codigo %d, esperado 2; saida:\n%s", cod, c.saida)
	}
	if !strings.Contains(c.saida.String(), r.Frase()) {
		t.Fatalf("saida sem a frase %q:\n%s", r.Frase(), c.saida)
	}
	if !strings.Contains(c.saida.String(), "1 tentar de novo") {
		t.Fatalf("saida sem menu:\n%s", c.saida)
	}
	if c.rodou {
		t.Fatal("rodou o Claude sem caminho")
	}
}

func TestSemCaminhoTentarDeNovo(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "1\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.diagRes = func(n int, _ *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		if n == 1 {
			return diag.Candidato{}, []diag.Resultado{{Caminho: "direto", Etapa: diag.EtapaDNS}}, false
		}
		return diag.Candidato{Nome: "direto", Discador: discadorFalso{}}, nil, true
	}
	if cod := c.rodar(); cod != 0 || !c.rodou {
		t.Fatalf("codigo %d rodou=%v; saida:\n%s", cod, c.rodou, c.saida)
	}
	if len(c.diags) != 2 {
		t.Fatalf("diagnosticos: %d", len(c.diags))
	}
}

func TestSessaoAnteriorCaiu(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "velho"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	// a sessao anterior caiu: perfil ficou aberto com dado novo
	escrever(t, l.Perfil, map[string]string{"a": "novo"})
	c.senhas = []string{"certa"}
	c.aoDiag = func() {
		// fechou (guardou "novo") e reabriu antes do diagnostico
		b, err := os.ReadFile(filepath.Join(l.Perfil, "a"))
		if err != nil || string(b) != "novo" {
			t.Errorf("perfil no diagnostico: %q %v", b, err)
		}
		if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "novo" {
			t.Errorf("cofre antes do diagnostico tem %q", got)
		}
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if c.pedidas != 1 {
		t.Fatalf("senha pedida %d vezes, esperado 1 (reusa para abrir)", c.pedidas)
	}
	if len(c.diags) != 1 {
		t.Fatal("nao chegou ao diagnostico")
	}
	vaziaOuAusente(t, l.Perfil)
	if !strings.Contains(c.saida.String(), "não foi fechada") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestSessaoAnteriorCaiuSenhaErradaNaoFecha(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "velho"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	escrever(t, l.Perfil, map[string]string{"a": "novo"})
	antes, _ := os.ReadFile(l.Cofre)
	c.senhas = []string{"errada"}
	if cod := c.rodar(); cod != 1 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	depois, _ := os.ReadFile(l.Cofre)
	if !bytes.Equal(antes, depois) {
		t.Fatal("cofre trocado com senha errada")
	}
	if b, _ := os.ReadFile(filepath.Join(l.Perfil, "a")); string(b) != "novo" {
		t.Fatal("perfil aberto perdido")
	}
}

func TestSessaoAnteriorCaiuModoSessao(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "")
	l := c.d.Layout
	c.gravarConfig(config.Config{Versao: 1, ModoSessao: true})
	escrever(t, l.Perfil, map[string]string{".credentials.json": "velho"})
	c.aoDiag = func() {
		if _, err := os.Stat(filepath.Join(l.Perfil, ".credentials.json")); err == nil {
			t.Error("modo sessao nao limpou o perfil antes do diagnostico")
		}
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
}

func TestConfigSumiuComCofre(t *testing.T) { // Ruling R5
	c := novoCenario(t, layout.LocalDisco, "\n")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.senhas = []string{"certa"}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if strings.Contains(c.saida.String(), "Proteger seus dados") {
		t.Fatal("tratou como primeira vez com cofre existente")
	}
	cfg := lerConfig(t, l.Config)
	if !cfg.Protegido || cfg.ModoSessao {
		t.Fatalf("config = %+v", cfg)
	}
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "1" {
		t.Fatalf("cofre tem %q", got)
	}
}

func TestOutraInstancia(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	liberar, err := config.Travar(c.d.Layout.Trava)
	if err != nil {
		t.Fatal(err)
	}
	defer liberar()
	if cod := c.rodar(); cod != 3 {
		t.Fatalf("codigo %d, esperado 3", cod)
	}
	if !strings.Contains(c.saida.String(), "já está aberto") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestMensagemSeguranca(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "\n")
	c.rodar()
	s := c.saida.String()
	for _, k := range []string{"não protege", "keylogger", "Tails"} {
		if !strings.Contains(s, k) {
			t.Fatalf("saida sem %q:\n%s", k, s)
		}
	}
}

func TestSemMensagemSegurancaDepois(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "")
	c.gravarConfig(config.Config{Versao: 1, ModoSessao: true})
	c.rodar()
	if strings.Contains(c.saida.String(), "não protege") {
		t.Fatal("mensagem de seguranca repetida")
	}
}

func TestPedeLoginBasic(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "fulano\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.senhas = []string{"segredo"}
	c.diagRes = func(n int, login *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		if login == nil {
			return diag.Candidato{}, []diag.Resultado{
				{Caminho: "direto", Etapa: diag.EtapaTCP},
				{Caminho: "proxy do sistema", Etapa: diag.EtapaTCP, PedeLogin: true, Esquemas: []string{"NTLM", "Basic"}},
			}, false
		}
		return diag.Candidato{Nome: "proxy do sistema", Discador: discadorFalso{}}, nil, true
	}
	if cod := c.rodar(); cod != 0 || !c.rodou {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if len(c.diags) != 2 || c.diags[1] == nil || c.diags[1].Usuario != "fulano" || c.diags[1].Senha != "segredo" {
		t.Fatalf("logins: %+v", c.diags)
	}
	if strings.Contains(c.saida.String(), "segredo") {
		t.Fatal("senha do proxy na saida")
	}
}

func TestPedeLoginUmaVezSo(t *testing.T) { // Ruling R8: no maximo uma vez
	c := novoCenario(t, layout.LocalPendrive, "fulano\n1\n0\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.senhas = []string{"segredo"}
	c.diagRes = func(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		return diag.Candidato{}, []diag.Resultado{
			{Caminho: "proxy do sistema", Etapa: diag.EtapaTCP, PedeLogin: true, Esquemas: []string{"Basic"}},
		}, false
	}
	if cod := c.rodar(); cod != 2 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if c.pedidas != 1 {
		t.Fatalf("senha do proxy pedida %d vezes", c.pedidas)
	}
	if len(c.diags) != 3 { // sem login, com login, tentar de novo (com o mesmo login)
		t.Fatalf("diagnosticos: %d", len(c.diags))
	}
	if c.diags[2] == nil {
		t.Fatal("tentar de novo perdeu o login")
	}
}

func TestPedeLoginNTLMNaoSuportado(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "0\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.diagRes = func(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		return diag.Candidato{}, []diag.Resultado{
			{Caminho: "proxy do sistema", Etapa: diag.EtapaTCP, PedeLogin: true, Esquemas: []string{"NTLM", "Negotiate"}},
		}, false
	}
	if cod := c.rodar(); cod != 2 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if c.pedidas != 0 || len(c.diags) != 1 {
		t.Fatalf("pediu login de NTLM: senhas=%d diags=%d", c.pedidas, len(c.diags))
	}
	if !strings.Contains(c.saida.String(), "não é suportado") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestOKLembraCaminho(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	c.diagRes = func(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		return diag.Candidato{Nome: "DNS público", Discador: discadorFalso{}}, nil, true
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d", cod)
	}
	if got := diag.CaminhoLembrado(c.d.Layout.Perfil); got != "DNS público" {
		t.Fatalf("lembrado %q", got)
	}
}

func TestAtualizacaoSuspeitaSegue(t *testing.T) { // Ruling R7
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	orig := c.garantir
	c.garantir = func() (string, string, error) {
		exe, bash, _ := orig()
		return exe, bash, errors.Join(baixar.ErrAtualizacaoSuspeita, errors.New("hash"))
	}
	if cod := c.rodar(); cod != 0 || !c.rodou {
		t.Fatalf("codigo %d rodou=%v; saida:\n%s", cod, c.rodou, c.saida)
	}
	if !strings.Contains(c.saida.String(), "não conferiu") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestGarantirFalha(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	c.garantir = func() (string, string, error) {
		return "", "", errors.Join(baixar.ErrLocalCorrompido, errors.New("rede"))
	}
	if cod := c.rodar(); cod != 1 || c.rodou {
		t.Fatalf("codigo %d rodou=%v", cod, c.rodou)
	}
}

func TestBashAusente(t *testing.T) { // Ruling R4
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	orig := c.garantir
	c.garantir = func() (string, string, error) {
		exe, bash, err := orig()
		os.Remove(bash)
		return exe, bash, err
	}
	if cod := c.rodar(); cod != 1 || c.rodou {
		t.Fatalf("codigo %d rodou=%v", cod, c.rodou)
	}
}

func TestDentroDoPerfilRealPadraoNaoSai(t *testing.T) { // Ruling R11
	c := novoCenario(t, layout.LocalPendrive, "\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.d.PerfilReal = filepath.Dir(c.d.Layout.ExeDir)
	if cod := c.rodar(); cod != 1 || c.rodou || len(c.diags) != 0 {
		t.Fatalf("codigo %d rodou=%v; saida:\n%s", cod, c.rodou, c.saida)
	}
	out := c.saida.String()
	if !strings.Contains(out, "Continuar mesmo assim? [s/N]") || !strings.Contains(out, "Mova o andarilho.exe para a raiz do pendrive") {
		t.Fatalf("saida: %s", out)
	}
}

func TestDentroDoPerfilRealSimSegue(t *testing.T) { // Ruling R11
	c := novoCenario(t, layout.LocalPendrive, "s\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.d.PerfilReal = filepath.Dir(c.d.Layout.ExeDir)
	if cod := c.rodar(); cod != 0 || !c.rodou {
		t.Fatalf("codigo %d rodou=%v; saida:\n%s", cod, c.rodou, c.saida)
	}
	if !strings.Contains(c.saida.String(), "de dentro da pasta de usuário desta máquina") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestForaDoPerfilRealNaoPergunta(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	if cod := c.rodar(); cod != 0 || strings.Contains(c.saida.String(), "Continuar mesmo assim") {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
}

func TestAmbienteComToken(t *testing.T) { // Ruling R8
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d", cod)
	}
	var https string
	for _, kv := range c.amb {
		if strings.HasPrefix(kv, "HTTPS_PROXY=") {
			https = strings.TrimPrefix(kv, "HTTPS_PROXY=")
		}
	}
	if !strings.HasPrefix(https, "http://andarilho:") || !strings.Contains(https, "@127.0.0.1:") {
		t.Fatalf("HTTPS_PROXY = %q", https)
	}
	if strings.Contains(c.saida.String(), https) {
		t.Fatal("token do proxy na saida")
	}
}

func TestPrimeiraExecucaoLentaAvisada(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	c.rodar()
	if !strings.Contains(c.saida.String(), "alguns minutos") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestFecharFalhaPastaVaziaNaoEhPerda(t *testing.T) { // Ruling R6
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	c.senhas = []string{"certa"}
	antes, _ := os.ReadFile(l.Cofre)
	// o Claude "apaga" o perfil inteiro: Fechar recusa trocar por vazio
	c.aoRodar = func() { os.RemoveAll(l.Perfil); os.MkdirAll(l.Perfil, 0o755) }
	cod := c.rodar()
	depois, _ := os.ReadFile(l.Cofre)
	if !bytes.Equal(antes, depois) {
		t.Fatal("cofre trocado por vazio")
	}
	if !strings.Contains(c.saida.String(), "cofre anterior continua intacto") {
		t.Fatalf("codigo %d saida: %s", cod, c.saida)
	}
}

func TestTextosSemVazio(t *testing.T) {
	for i, s := range []string{msgSeguranca, msgSemRecuperacao, msgJaAberto} {
		if strings.TrimSpace(s) == "" {
			t.Fatal(fmt.Sprint("texto vazio ", i))
		}
	}
}

// ---- rodada de correção 1 ----

func TestRestosDeLimpezaNaoSaoSelados(t *testing.T) { // Critical 1 (a)
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	// limpeza anterior parou no meio: restos zerados em .apagando
	escrever(t, l.Perfil+".apagando", map[string]string{"a": "\x00\x00"})
	c.senhas = []string{"certa"}
	c.aoRodar = func() {
		if b, _ := os.ReadFile(filepath.Join(l.Perfil, "a")); string(b) != "1" {
			t.Errorf("perfil aberto tem %q", b)
		}
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if strings.Contains(c.saida.String(), "não foi fechada") {
		t.Fatal("tratou restos como sessão que caiu")
	}
	if _, err := os.Stat(l.Perfil + ".apagando"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("restos ficaram")
	}
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "1" {
		t.Fatalf("cofre tem %q", got)
	}
}

func TestQuedaDuranteAbrir(t *testing.T) { // Critical 1 (b)
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	escrever(t, l.Perfil+".abrindo", map[string]string{"a": "parc"})
	c.senhas = []string{"certa"}
	c.aoRodar = func() {
		if b, _ := os.ReadFile(filepath.Join(l.Perfil, "a")); string(b) != "1" {
			t.Errorf("perfil aberto tem %q", b)
		}
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if c.pedidas != 1 || strings.Contains(c.saida.String(), "não foi fechada") {
		t.Fatalf("pedidas=%d saida:\n%s", c.pedidas, c.saida)
	}
	if _, err := os.Stat(l.Perfil + ".abrindo"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("restos de .abrindo ficaram")
	}
}

func TestPastaPresaAvisoForte(t *testing.T) { // rodada 2 A (lento: insiste no rename ~6 s)
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	c.senhas = []string{"certa"}
	var preso *os.File
	c.aoRodar = func() {
		escrever(t, l.Perfil, map[string]string{"a": "2"})
		// um "antivírus" segura um arquivo: a pasta não sai do lugar
		f, err := os.Open(filepath.Join(l.Perfil, "a"))
		if err != nil {
			t.Fatal(err)
		}
		preso = f
	}
	cod := c.rodar()
	if preso != nil {
		preso.Close()
	}
	if cod != 1 {
		t.Fatalf("codigo %d, esperado 1; saida:\n%s", cod, c.saida)
	}
	if !strings.Contains(c.saida.String(), "Não retire o pendrive") || !strings.Contains(c.saida.String(), l.Perfil) {
		t.Fatalf("faltou o aviso forte:\n%s", c.saida)
	}
	// nada zerado na pasta que ficou
	if b, _ := os.ReadFile(filepath.Join(l.Perfil, "a")); string(b) != "2" {
		t.Fatalf("perfil ficou com %q", b)
	}
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "2" {
		t.Fatalf("cofre tem %q", got)
	}
	// próxima execução: nada se perde
	c2 := novoCenario(t, layout.LocalPendrive, "")
	c2.d.Layout = l
	c2.senhas = []string{"certa"}
	if cod := c2.rodar(); cod != 0 {
		t.Fatalf("2ª execução: codigo %d; saida:\n%s", cod, c2.saida)
	}
	vaziaOuAusente(t, l.Perfil)
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "2" {
		t.Fatalf("cofre depois da 2ª execução tem %q", got)
	}
}

func TestProtegidoApagaHomeETemp(t *testing.T) { // Important 2
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	c.senhas = []string{"certa"}
	home := filepath.Join(l.Dados, "home")
	escrever(t, l.Temp, map[string]string{"velho.tmp": "x"}) // sessão anterior
	c.aoDiag = func() {
		if _, err := os.Stat(filepath.Join(l.Temp, "velho.tmp")); err == nil {
			t.Error("temp da sessão anterior não foi apagado no início")
		}
	}
	c.aoRodar = func() {
		escrever(t, l.Temp, map[string]string{"claude/x": "segredo"})
		escrever(t, home, map[string]string{"AppData/Local/claude-cli-nodejs/mcp.log": "segredo"})
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	vaziaOuAusente(t, l.Temp)
	vaziaOuAusente(t, home)
	if _, err := os.Stat(filepath.Join(l.Programas, "claude", "1.0.0", "claude.exe")); err != nil {
		t.Fatal("programas não podem ser apagados")
	}
}

func TestCofreExisteForcaProtegido(t *testing.T) { // minor 4
	c := novoCenario(t, layout.LocalDisco, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, ModoSessao: true})
	c.senhas = []string{"certa"}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if c.pedidas == 0 {
		t.Fatal("cofre existente sem pedir senha")
	}
	if cfg := lerConfig(t, l.Config); !cfg.Protegido || cfg.ModoSessao {
		t.Fatalf("config = %+v", cfg)
	}
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "1" {
		t.Fatalf("cofre tem %q", got)
	}
}

func TestConfigIlegivelGuardada(t *testing.T) { // minor 4
	c := novoCenario(t, layout.LocalPendrive, "n\n")
	l := c.d.Layout
	os.MkdirAll(l.Dados, 0o755)
	os.WriteFile(l.Config, []byte("{lixo"), 0o644)
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	m, _ := filepath.Glob(l.Config + ".ilegivel-*")
	if len(m) != 1 {
		t.Fatalf("guardadas: %v", m)
	}
	if b, err := os.ReadFile(m[0]); err != nil || string(b) != "{lixo" {
		t.Fatalf("config ilegível não foi guardada: %q %v", b, err)
	}
	if !strings.Contains(c.saida.String(), m[0]) {
		t.Fatalf("saida:\n%s", c.saida)
	}
}

func TestNaoSuportadoListaEsquemas(t *testing.T) { // minor 5
	c := novoCenario(t, layout.LocalPendrive, "0\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.diagRes = func(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		return diag.Candidato{}, []diag.Resultado{
			{Caminho: "proxy do sistema", Etapa: diag.EtapaTCP, PedeLogin: true, Esquemas: []string{"Kerberos"}},
		}, false
	}
	c.rodar()
	if !strings.Contains(c.saida.String(), "(Kerberos) não é suportado") {
		t.Fatalf("saida:\n%s", c.saida)
	}
}

func TestLocalCorrompidoHashRuim(t *testing.T) { // minor 5
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	c.garantir = func() (string, string, error) {
		return "", "", errors.Join(baixar.ErrLocalCorrompido, baixar.ErrHashDiferente)
	}
	if cod := c.rodar(); cod != 1 {
		t.Fatalf("codigo %d", cod)
	}
	s := c.saida.String()
	if strings.Contains(s, "não há rede") || !strings.Contains(s, "não conferiu") {
		t.Fatalf("saida:\n%s", s)
	}
}

func TestCofreDanificado(t *testing.T) { // minor 6
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	os.MkdirAll(l.Dados, 0o755)
	os.WriteFile(l.Cofre, []byte("nao e cofre"), 0o600)
	c.senhas = []string{"qualquer"}
	if cod := c.rodar(); cod != 1 {
		t.Fatalf("codigo %d", cod)
	}
	s := c.saida.String()
	if !strings.Contains(s, "danificado") || !strings.Contains(s, l.Cofre) {
		t.Fatalf("saida:\n%s", s)
	}
	if b, _ := os.ReadFile(l.Cofre); string(b) != "nao e cofre" {
		t.Fatal("cofre danificado foi mexido")
	}
	if c.pedidas != 1 {
		t.Fatalf("senha pedida %d vezes (formato não é senha errada)", c.pedidas)
	}
}

// ---- rodada de correção 2 ----

// fecharQue faz o Fechar de verdade e devolve erroExtra no lugar de nil
// nas primeiras n chamadas (simula a limpeza que não terminou).
func (c *cenario) fecharQue(n int, selar bool, erroExtra error) *int {
	chamadas := 0
	c.d.Fechar = func(pasta, arq string, senha []byte) error {
		chamadas++
		if chamadas > n {
			return cofre.Fechar(pasta, arq, senha)
		}
		if selar {
			if err := cofre.Fechar(pasta, arq, senha); err != nil {
				return err
			}
		}
		return erroExtra
	}
	return &chamadas
}

func TestLimpezaSoNaLixeiraEhSucesso(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	c.senhas = []string{"certa"}
	c.fecharQue(1, true, fmt.Errorf("%w: lixeira presa", cofre.ErrLimpezaIncompleta))
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if !strings.Contains(c.saida.String(), "próxima vez") || strings.Contains(c.saida.String(), "Não retire") {
		t.Fatalf("saida:\n%s", c.saida)
	}
	vaziaOuAusente(t, l.Perfil)
}

func TestRecuperacaoComLimpezaIncompletaSegue(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "velho"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	escrever(t, l.Perfil, map[string]string{"a": "novo"})
	c.senhas = []string{"certa"}
	c.fecharQue(1, true, fmt.Errorf("%w: lixeira presa", cofre.ErrLimpezaIncompleta))
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if len(c.diags) != 1 || !c.rodou {
		t.Fatal("não seguiu depois da recuperação")
	}
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "novo" {
		t.Fatalf("cofre tem %q", got)
	}
}

func TestRecuperacaoComPastaPresaPara(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "velho"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	escrever(t, l.Perfil, map[string]string{"a": "novo"})
	c.senhas = []string{"certa"}
	c.fecharQue(1, false, fmt.Errorf("%w: %w: x", cofre.ErrLimpezaIncompleta, cofre.ErrPastaAindaAberta))
	if cod := c.rodar(); cod != 1 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if len(c.diags) != 0 || !strings.Contains(c.saida.String(), "Não retire o pendrive") {
		t.Fatalf("saida:\n%s", c.saida)
	}
	if b, _ := os.ReadFile(filepath.Join(l.Perfil, "a")); string(b) != "novo" {
		t.Fatal("perfil mexido")
	}
}

func TestAvisoDownloadCancela(t *testing.T) {
	if !strings.Contains(msgBaixandoClaude, "cancela") {
		t.Fatal(msgBaixandoClaude)
	}
}

// ---- revisão final ----

func TestAtualizacaoPerguntaPadraoNao(t *testing.T) { // Ruling R12
	c := novoCenario(t, layout.LocalPendrive, "\n")
	c.gravarConfig(config.Config{Versao: 1})
	orig := c.garantir
	var resp *bool
	c.garantir = func() (string, string, error) {
		r := c.perguntar(msgPerguntaAtualizar)
		resp = &r
		return orig()
	}
	if cod := c.rodar(); cod != 0 || !c.rodou {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if resp == nil || *resp {
		t.Fatalf("Enter devia ser NÃO (resp=%v)", resp)
	}
	if !strings.Contains(c.saida.String(), "Há uma versão nova do Claude Code (~400 MB). Baixar agora? [s/N]") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestAtualizacaoPerguntaSim(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "s\n")
	c.gravarConfig(config.Config{Versao: 1})
	orig := c.garantir
	resp := false
	c.garantir = func() (string, string, error) {
		resp = c.perguntar(msgPerguntaAtualizar)
		return orig()
	}
	if cod := c.rodar(); cod != 0 || !resp {
		t.Fatalf("codigo %d resp=%v", cod, resp)
	}
}

func TestDownloadParadoMensagem(t *testing.T) { // Ruling R12
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	c.garantir = func() (string, string, error) {
		return "", "", fmt.Errorf("x: %w", baixar.ErrParado)
	}
	if cod := c.rodar(); cod != 1 || c.rodou {
		t.Fatalf("codigo %d", cod)
	}
	if !strings.Contains(c.saida.String(), "continua de onde parou") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestAvisoLoginNoNavegador(t *testing.T) { // revisão final, item 7
	c := novoCenario(t, layout.LocalPendrive, "")
	c.gravarConfig(config.Config{Versao: 1})
	c.rodar()
	if !strings.Contains(c.saida.String(), "use uma janela anônima do navegador e feche-a ao terminar") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestPrimeiraVezApagaRestosDeOutraPessoa(t *testing.T) { // minor (a)
	c := novoCenario(t, layout.LocalPendrive, "\n")
	l := c.d.Layout
	// sem config e sem cofre, mas com o login de alguém que usou antes
	escrever(t, l.Perfil, map[string]string{".credentials.json": "token de outra pessoa"})
	escrever(t, filepath.Join(l.Dados, "home"), map[string]string{"x.txt": "x"})
	escrever(t, l.Temp, map[string]string{"t.tmp": "t"})
	var visto bool
	c.aoDiag = func() {
		_, err := os.Stat(filepath.Join(l.Perfil, ".credentials.json"))
		visto = err == nil
		vaziaOuAusente(t, filepath.Join(l.Dados, "home"))
		vaziaOuAusente(t, l.Temp)
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if visto {
		t.Fatal("login de outra pessoa reaproveitado")
	}
}

func TestPrimeiraVezComCofreNaoApaga(t *testing.T) { // minor (a) x Ruling R5
	c := novoCenario(t, layout.LocalPendrive, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	os.Remove(l.Config)
	c.senhas = []string{"certa"}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if got := conteudoDoCofre(t, l.Cofre, "certa", "a"); got != "1" {
		t.Fatalf("cofre tem %q", got)
	}
}

func TestSenhaDoProxyRecusada(t *testing.T) { // minor (b)
	c := novoCenario(t, layout.LocalPendrive, "fulano\n0\n")
	c.gravarConfig(config.Config{Versao: 1})
	c.senhas = []string{"errada"}
	c.diagRes = func(int, *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
		return diag.Candidato{}, []diag.Resultado{
			{Caminho: "proxy do sistema", Etapa: diag.EtapaTCP, PedeLogin: true, Esquemas: []string{"Basic"}},
		}, false
	}
	if cod := c.rodar(); cod != 2 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if !strings.Contains(c.saida.String(), "Usuário ou senha do proxy recusados; abra o Andarilho de novo para tentar outra vez.") {
		t.Fatalf("saida: %s", c.saida)
	}
}

func TestPastaPresaNoDiscoNaoFalaDePendrive(t *testing.T) { // minor (c)
	c := novoCenario(t, layout.LocalDisco, "")
	l := c.d.Layout
	c.criarCofre("certa", map[string]string{"a": "1"})
	c.gravarConfig(config.Config{Versao: 1, Protegido: true})
	c.senhas = []string{"certa"}
	c.d.Fechar = func(pasta, arquivo string, senha []byte) error {
		return cofre.ErrPastaAindaAberta
	}
	c.rodar()
	out := c.saida.String()
	if !strings.Contains(out, l.Perfil) || !strings.Contains(out, "ainda tem arquivos abertos") || strings.Contains(out, "pendrive") {
		t.Fatalf("saida: %s", out)
	}
}

func TestSessaoUsaCatalogoEN(t *testing.T) {
	c := novoCenario(t, layout.LocalDisco, "\n")
	c.d.Idioma = "en"
	l := c.d.Layout
	c.aoRodar = func() {
		escrever(t, l.Perfil, map[string]string{".credentials.json": "token"})
	}
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if !strings.Contains(c.saida.String(), textosEN().MsgNoDisco) {
		t.Fatalf("saida nao usou EN:\n%s", c.saida)
	}
	if strings.Contains(c.saida.String(), textosPT().MsgNoDisco) {
		t.Fatalf("saida ainda tem PT")
	}
}

func TestIdiomaPersistidoNoConfig(t *testing.T) {
	c := novoCenario(t, layout.LocalPendrive, "n\n")
	l := c.d.Layout
	c.aoRodar = func() { escrever(t, l.Perfil, map[string]string{"a": "1"}) }
	if cod := c.rodar(); cod != 0 {
		t.Fatalf("codigo %d; saida:\n%s", cod, c.saida)
	}
	if cfg := lerConfig(t, l.Config); cfg.Idioma != "pt" {
		t.Fatalf("config.Idioma = %q, quero \"pt\"", cfg.Idioma)
	}
}

func TestAjudaMencionaIdioma(t *testing.T) {
	for _, id := range []idioma.Idioma{idioma.PT, idioma.EN} {
		if !strings.Contains(Ajuda(id), "--idioma") {
			t.Errorf("Ajuda(%q) nao menciona --idioma", id)
		}
	}
}
