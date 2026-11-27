package diag

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rvneves/andarilho/internal/proxy"
	"github.com/rvneves/andarilho/internal/sysproxy"
)

// discFunc adapta uma funcao a proxy.Discador.
type discFunc func(ctx context.Context, network, addr string) (net.Conn, error)

func (f discFunc) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return f(ctx, network, addr)
}

// paraServidor ignora addr e conecta no servidor de teste, contando chamadas.
func paraServidor(srv *httptest.Server, n *int32) proxy.Discador {
	return discFunc(func(ctx context.Context, network, addr string) (net.Conn, error) {
		if n != nil {
			atomic.AddInt32(n, 1)
		}
		var d net.Dialer
		return d.DialContext(ctx, "tcp", srv.Listener.Addr().String())
	})
}

func falha(err error, n *int32) proxy.Discador {
	return discFunc(func(ctx context.Context, network, addr string) (net.Conn, error) {
		if n != nil {
			atomic.AddInt32(n, 1)
		}
		return nil, err
	})
}

func servidor(t *testing.T) (*httptest.Server, testador) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("CF-RAY", "teste") // endpoint genuino da Anthropic manda CF-RAY
		w.WriteHeader(http.StatusNotFound) // qualquer status serve
	}))
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return srv, testador{raizes: pool}
}

// servidorCom devolve um servidor TLS com status, cabecalhos e corpo dados,
// e um testador que confia nele.
func servidorCom(t *testing.T, status int, headers map[string]string, corpo string) (*httptest.Server, testador) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		io.WriteString(w, corpo)
	}))
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return srv, testador{raizes: pool}
}

func TestRespostaComBlockPageNaoEOK(t *testing.T) {
	srv, ts := servidorCom(t, 503, nil, "<html>bloqueado</html>")
	r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if r.Etapa != EtapaBloqueado || !r.Bloqueado {
		t.Fatalf("esperava bloqueado, veio %+v", r)
	}
}

func TestRespostaGenuinaEOK(t *testing.T) {
	srv, ts := servidorCom(t, 200, map[string]string{"CF-RAY": "abc-TXL"}, "ok")
	r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if r.Etapa != EtapaOK || r.Bloqueado {
		t.Fatalf("esperava OK, veio %+v", r)
	}
}

func TestStatus403SemCFRayEBloqueado(t *testing.T) {
	srv, ts := servidorCom(t, 403, nil, "<html>forbidden</html>")
	r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if !r.Bloqueado {
		t.Fatalf("403 sem CF-RAY deveria ser bloqueado: %+v", r)
	}
}

func TestRedeInspecionaQuandoSistemaConfiaMasPublicaNao(t *testing.T) {
	srv, ts := servidorCom(t, 200, map[string]string{"CF-RAY": "x"}, "ok")
	ts.raizesPublicas = x509.NewCertPool() // vazio: nenhuma publica confia
	r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if !r.Inspecionada {
		t.Fatalf("deveria detectar inspecao: %+v", r)
	}
	if r.Etapa != EtapaOK {
		t.Fatal("inspecao nao impede o acesso; so avisa")
	}
	if r.EmissorCert == "" {
		t.Fatal("deveria registrar o emissor do certificado")
	}
}

func TestSemInspecaoQuandoPublicaConfia(t *testing.T) {
	srv, ts := servidorCom(t, 200, map[string]string{"CF-RAY": "x"}, "ok")
	ts.raizesPublicas = ts.raizes // as mesmas do servidor: confia
	r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if r.Inspecionada {
		t.Fatalf("nao deveria acusar inspecao: %+v", r)
	}
}

// o certificado do httptest vale para example.com
const alvoTeste = "example.com"

func TestOK(t *testing.T) {
	srv, ts := servidor(t)
	r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if r.Etapa != EtapaOK || r.Interceptado || r.PedeLogin {
		t.Fatalf("resultado = %+v", r)
	}
	if r.Frase() == "" {
		t.Fatal("frase vazia")
	}
}

func TestDNSFalha(t *testing.T) {
	err := &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: Alvo, IsNotFound: true}}
	r := Testar(context.Background(), falha(err, nil), Alvo)
	if r.Etapa != EtapaDNS {
		t.Fatalf("etapa = %q (%+v)", r.Etapa, r)
	}
	if !strings.Contains(r.Frase(), "api.anthropic.com") {
		t.Fatalf("frase = %q", r.Frase())
	}
}

func TestDNSFalhaDoH(t *testing.T) {
	err := fmt.Errorf("doh: resolver %q: %w", Alvo, errors.New("cloudflare: HTTP 403"))
	r := Testar(context.Background(), falha(err, nil), Alvo)
	if r.Etapa != EtapaDNS {
		t.Fatalf("etapa = %q", r.Etapa)
	}
}

func TestDNSDoProxyNaoEDoAlvo(t *testing.T) {
	// o nome que nao resolve e o do proxy, nao o do alvo
	err := fmt.Errorf("proxy: conectar no proxy de cima proxy.local:8080: %w",
		&net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "proxy.local", IsNotFound: true}})
	r := Testar(context.Background(), falha(err, nil), Alvo)
	if r.Etapa != EtapaTCP {
		t.Fatalf("etapa = %q", r.Etapa)
	}
}

func TestTCPRecusado(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	d := discFunc(func(ctx context.Context, network, _ string) (net.Conn, error) {
		var nd net.Dialer
		return nd.DialContext(ctx, network, addr)
	})
	r := Testar(context.Background(), d, Alvo)
	if r.Etapa != EtapaTCP || r.Frase() == "" {
		t.Fatalf("resultado = %+v", r)
	}
}

func TestCertificadoInvalidoInterceptado(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	// sem o certificado do servidor nas raizes: autoassinado = desconhecido
	r := testador{raizes: x509.NewCertPool()}.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if r.Etapa != EtapaTLS || !r.Interceptado {
		t.Fatalf("resultado = %+v", r)
	}
	f := r.Frase()
	if !strings.Contains(f, "interceptada") {
		t.Fatalf("frase = %q", f)
	}
}

func TestNomeErradoInterceptado(t *testing.T) {
	srv, ts := servidor(t)
	r := ts.testar(context.Background(), paraServidor(srv, nil), Alvo) // cert e de example.com
	if r.Etapa != EtapaTLS || !r.Interceptado {
		t.Fatalf("resultado = %+v", r)
	}
}

func TestTLSOutroErroNaoInterceptado(t *testing.T) {
	// servidor que nao fala TLS: responde lixo e fecha
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, "HTTP/1.0 400 nada de TLS aqui\r\n\r\n")
			c.Close()
		}
	}()
	d := discFunc(func(ctx context.Context, network, _ string) (net.Conn, error) {
		var nd net.Dialer
		return nd.DialContext(ctx, network, ln.Addr().String())
	})
	r := Testar(context.Background(), d, Alvo)
	if r.Etapa != EtapaTLS || r.Interceptado {
		t.Fatalf("resultado = %+v", r)
	}
}

func TestHTTPSemResposta(t *testing.T) {
	// TLS ok, mas o servidor fecha sem responder ao GET
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		c, _, _ := hj.Hijack()
		c.Close()
	}))
	srv.StartTLS()
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	r := testador{raizes: pool}.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
	if r.Etapa != EtapaHTTP {
		t.Fatalf("resultado = %+v", r)
	}
}

func TestPedeLogin(t *testing.T) {
	err := fmt.Errorf("embrulho: %w", &proxy.ErroPedeLogin{Esquemas: []string{"NTLM", "Basic"}})
	r := Testar(context.Background(), falha(err, nil), Alvo)
	if !r.PedeLogin {
		t.Fatalf("resultado = %+v", r)
	}
	if len(r.Esquemas) != 2 || r.Esquemas[0] != "NTLM" {
		t.Fatalf("esquemas = %v", r.Esquemas)
	}
	if !strings.Contains(r.Frase(), "usuário e senha") {
		t.Fatalf("frase = %q", r.Frase())
	}
	r2 := Testar(context.Background(), falha(proxy.ErrProxyPedeLogin, nil), Alvo)
	if !r2.PedeLogin {
		t.Fatalf("sentinela: %+v", r2)
	}
}

func TestFraseNaoMostraSenha(t *testing.T) {
	err := fmt.Errorf("proxy: conectar no proxy de cima %s: %w", "10.0.0.1:3128", errors.New("connection refused"))
	r := Testar(context.Background(), falha(err, nil), Alvo)
	r.Caminho = "proxy do sistema"
	if strings.Contains(r.Frase(), "10.0.0.1") {
		t.Fatalf("frase traz detalhe tecnico: %q", r.Frase())
	}
}

func TestEscolherSegundo(t *testing.T) {
	srv, ts := servidor(t)
	var n3 int32
	cands := []Candidato{
		{Nome: "direto", Discador: falha(errors.New("connection refused"), nil)},
		{Nome: "proxy do sistema", Discador: paraServidor(srv, nil)},
		{Nome: "DNS público", Discador: paraServidor(srv, &n3)},
	}
	c, res, ok := ts.escolher(context.Background(), cands, alvoTeste)
	if !ok || c.Nome != "proxy do sistema" {
		t.Fatalf("escolhido = %q ok=%v", c.Nome, ok)
	}
	if len(res) != 2 {
		t.Fatalf("resultados = %d", len(res))
	}
	if res[0].Caminho != "direto" || res[1].Caminho != "proxy do sistema" || res[1].Etapa != EtapaOK {
		t.Fatalf("resultados = %+v", res)
	}
	if n3 != 0 {
		t.Fatal("testou candidato depois do primeiro OK")
	}
}

func TestEscolherNenhum(t *testing.T) {
	cands := []Candidato{
		{Nome: "direto", Discador: falha(errors.New("x"), nil)},
		{Nome: "DNS público", Discador: falha(errors.New("y"), nil)},
	}
	c, res, ok := Escolher(context.Background(), cands, Alvo)
	if ok || c.Nome != "" || len(res) != 2 {
		t.Fatalf("c=%+v res=%d ok=%v", c, len(res), ok)
	}
}

func TestLembradoPrimeiro(t *testing.T) {
	dir := t.TempDir()
	if got := CaminhoLembrado(dir); got != "" {
		t.Fatalf("sem arquivo: %q", got)
	}
	if err := LembrarCaminho(dir, "DNS público"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "andarilho-rede.json")); err != nil {
		t.Fatal(err)
	}
	lembrado := CaminhoLembrado(dir)
	if lembrado != "DNS público" {
		t.Fatalf("lembrado = %q", lembrado)
	}

	srv, ts := servidor(t)
	var n1 int32
	cands := []Candidato{
		{Nome: "direto", Discador: paraServidor(srv, &n1)},
		{Nome: "proxy do sistema", Discador: paraServidor(srv, &n1)},
		{Nome: "DNS público", Discador: paraServidor(srv, nil)},
	}
	ord := PriorizarLembrado(cands, lembrado)
	nomes := []string{ord[0].Nome, ord[1].Nome, ord[2].Nome}
	if fmt.Sprint(nomes) != "[DNS público direto proxy do sistema]" {
		t.Fatalf("ordem = %v", nomes)
	}
	if cands[0].Nome != "direto" {
		t.Fatal("alterou a fatia original")
	}
	c, res, ok := ts.escolher(context.Background(), ord, alvoTeste)
	if !ok || c.Nome != "DNS público" || len(res) != 1 || n1 != 0 {
		t.Fatalf("c=%q res=%d ok=%v n1=%d", c.Nome, len(res), ok, n1)
	}

	// nome desconhecido: ordem intacta
	if o := PriorizarLembrado(cands, "tor"); o[0].Nome != "direto" || len(o) != 3 {
		t.Fatalf("ordem = %+v", o)
	}
}

func TestCaminhoLembradoCorrompido(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "andarilho-rede.json"), []byte("{lixo"), 0o644)
	if got := CaminhoLembrado(dir); got != "" {
		t.Fatalf("corrompido: %q", got)
	}
	if err := LembrarCaminho(dir, "direto"); err != nil {
		t.Fatal(err)
	}
	if got := CaminhoLembrado(dir); got != "direto" {
		t.Fatalf("regravado: %q", got)
	}
	entradas, _ := os.ReadDir(dir)
	if len(entradas) != 1 {
		t.Fatalf("sobrou temporario: %v", entradas)
	}
}

func TestCandidatosPadrao(t *testing.T) {
	cs := CandidatosPadrao(sysproxy.Config{}, nil, nil)
	if len(cs) != 2 || cs[0].Nome != "direto" || cs[1].Nome != "DNS público" {
		t.Fatalf("sem proxy: %+v", nomesDe(cs))
	}
	if _, ok := cs[0].Discador.(proxy.Direto); !ok {
		t.Fatalf("direto = %T", cs[0].Discador)
	}
	if d, ok := cs[1].Discador.(proxy.Direto); !ok || d.Resolver == nil {
		t.Fatalf("DNS público = %#v", cs[1].Discador)
	}

	cfg := sysproxy.Config{Ativo: true, Servidor: "10.0.0.1:3128"}
	cs = CandidatosPadrao(cfg, nil, &Login{Usuario: "u", Senha: "s"})
	if fmt.Sprint(nomesDe(cs)) != "[direto proxy do sistema DNS público]" {
		t.Fatalf("com proxy: %v", nomesDe(cs))
	}
	pa, ok := cs[1].Discador.(proxy.ProxyAcima)
	if !ok || pa.Endereco != "10.0.0.1:3128" || pa.Usuario != "u" || pa.Senha != "s" {
		t.Fatalf("proxy = %#v", cs[1].Discador)
	}

	// PAC com erro: sem candidato de proxy
	cfg = sysproxy.Config{ScriptPAC: "http://wpad/proxy.pac"}
	cs = CandidatosPadrao(cfg, func(string) (string, error) { return "", errors.New("off") }, nil)
	if len(cs) != 2 {
		t.Fatalf("PAC com erro: %v", nomesDe(cs))
	}
	// PAC devolvendo proxy
	pac := `function FindProxyForURL(url, host) { return "PROXY pac.local:8080"; }`
	cs = CandidatosPadrao(cfg, func(string) (string, error) { return pac, nil }, nil)
	if len(cs) != 3 || cs[1].Discador.(proxy.ProxyAcima).Endereco != "pac.local:8080" {
		t.Fatalf("PAC: %v", nomesDe(cs))
	}
}

func nomesDe(cs []Candidato) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Nome)
	}
	return out
}

func TestBuscarPAC(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.pac":
			io.WriteString(w, "function FindProxyForURL(u,h){return \"DIRECT\";}")
		case "/grande.pac":
			w.Write(make([]byte, 1<<20+1))
		case "/limite.pac":
			w.Write(make([]byte, 1<<20))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	buscar := BuscarPAC(srv.Client())
	s, err := buscar(srv.URL + "/ok.pac")
	if err != nil || !strings.Contains(s, "FindProxyForURL") {
		t.Fatalf("ok: %q %v", s, err)
	}
	if s, err := buscar(srv.URL + "/limite.pac"); err != nil || len(s) != 1<<20 {
		t.Fatalf("limite: %d %v", len(s), err)
	}
	if _, err := buscar(srv.URL + "/grande.pac"); err == nil {
		t.Fatal("grande demais aceito")
	}
	if _, err := buscar(srv.URL + "/nada.pac"); err == nil {
		t.Fatal("404 aceito")
	}
	if BuscarPAC(nil) == nil {
		t.Fatal("cliente nil")
	}
}

func TestRelogioErradoNaoEInterceptacao(t *testing.T) {
	srv, ts := servidor(t)
	for _, desvio := range []time.Duration{200 * 365 * 24 * time.Hour, -200 * 365 * 24 * time.Hour} {
		ts.agora = func() time.Time { return time.Now().Add(desvio) }
		r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
		if r.Etapa != EtapaTLS || !r.RelogioErrado || r.Interceptado {
			t.Fatalf("desvio %v: %+v", desvio, r)
		}
		if !strings.Contains(r.Frase(), "relógio do Windows") || strings.Contains(r.Frase(), "interceptada") {
			t.Fatalf("frase = %q", r.Frase())
		}
	}
}

func TestExpiradoDeCADesconhecidaEInterceptado(t *testing.T) {
	// autoassinado fora das raizes + relogio deslocado: o verificador do Go
	// acusa Expired antes de UnknownAuthority; a sonda deve achar a CA falsa
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	for _, desvio := range []time.Duration{200 * 365 * 24 * time.Hour, -200 * 365 * 24 * time.Hour} {
		ts := testador{raizes: x509.NewCertPool(), agora: func() time.Time { return time.Now().Add(desvio) }}
		r := ts.testar(context.Background(), paraServidor(srv, nil), alvoTeste)
		if r.Etapa != EtapaTLS || !r.Interceptado || r.RelogioErrado {
			t.Fatalf("desvio %v: %+v", desvio, r)
		}
	}
}

func TestExpiradoComNomeErradoEInterceptado(t *testing.T) {
	srv, ts := servidor(t)
	ts.agora = func() time.Time { return time.Now().Add(200 * 365 * 24 * time.Hour) }
	r := ts.testar(context.Background(), paraServidor(srv, nil), Alvo) // cert e de example.com
	if !r.Interceptado || r.RelogioErrado {
		t.Fatalf("resultado = %+v", r)
	}
}

// TestSondaNaoMandaDados: servidor TLS com o certificado do httptest conta, por
// conexao, os bytes de aplicacao recebidos depois do handshake.
func TestSondaNaoMandaDados(t *testing.T) {
	base := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	base.StartTLS()
	defer base.Close()
	pool := x509.NewCertPool()
	pool.AddCert(base.Certificate())

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var conexoes, bytesApp int32
	feito := make(chan struct{}, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			atomic.AddInt32(&conexoes, 1)
			go func(c net.Conn) {
				defer func() { feito <- struct{}{} }()
				defer c.Close()
				tc := tls.Server(c, &tls.Config{Certificates: base.TLS.Certificates})
				c.SetDeadline(time.Now().Add(5 * time.Second))
				if tc.Handshake() != nil {
					return
				}
				n, _ := io.Copy(io.Discard, tc)
				atomic.AddInt32(&bytesApp, int32(n))
			}(c)
		}
	}()
	d := discFunc(func(ctx context.Context, network, _ string) (net.Conn, error) {
		var nd net.Dialer
		return nd.DialContext(ctx, network, ln.Addr().String())
	})
	ts := testador{raizes: pool, agora: func() time.Time { return time.Now().Add(200 * 365 * 24 * time.Hour) }}
	r := ts.testar(context.Background(), d, alvoTeste)
	if !r.RelogioErrado || r.Interceptado {
		t.Fatalf("resultado = %+v", r)
	}
	for i := int32(0); i < atomic.LoadInt32(&conexoes); i++ {
		select {
		case <-feito:
		case <-time.After(5 * time.Second):
			t.Fatal("servidor nao terminou")
		}
	}
	if n := atomic.LoadInt32(&conexoes); n != 2 {
		t.Fatalf("conexoes = %d, esperava teste + sonda", n)
	}
	if n := atomic.LoadInt32(&bytesApp); n != 0 {
		t.Fatalf("servidor recebeu %d bytes de aplicacao", n)
	}
}

func TestEscolherComAvisaCadaCandidato(t *testing.T) {
	srv, ts := servidor(t)
	cands := []Candidato{
		{Nome: "direto", Discador: falha(errors.New("connection refused"), nil)},
		{Nome: "proxy do sistema", Discador: paraServidor(srv, nil)},
	}
	var vistos []string
	_, _, ok := ts.escolherCom(context.Background(), cands, alvoTeste, func(r Resultado, d time.Duration) {
		if d < 0 {
			t.Errorf("duração negativa para %s", r.Caminho)
		}
		vistos = append(vistos, r.Caminho+"="+string(r.Etapa))
	})
	if !ok {
		t.Fatal("deveria achar caminho")
	}
	if len(vistos) != 2 || vistos[0] != "direto=tcp" || vistos[1] != "proxy do sistema=ok" {
		t.Fatalf("avisos = %v", vistos)
	}
}
