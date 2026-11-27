package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// clienteVia devolve um cliente HTTP que confia no servidor TLS de teste e
// sai pelo proxy local.
func clienteVia(t *testing.T, alvo *httptest.Server, s *Servidor) *http.Client {
	t.Helper()
	u, err := url.Parse(s.Endereco())
	if err != nil {
		t.Fatal(err)
	}
	// Clona o transporte do cliente de teste (que confia no TLS do alvo) num
	// cliente novo, em vez de mutar o *http.Client compartilhado que
	// alvo.Client() devolve — senão o teste concorrente corre ao reconfigurar
	// o mesmo cliente enquanto outra goroutine o usa (data race).
	tr := alvo.Client().Transport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(u)
	tr.DisableKeepAlives = true
	return &http.Client{Transport: tr, Timeout: 10 * time.Second}
}

func alvoTLS(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ola do alvo")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func iniciar(t *testing.T, d Discador) *Servidor {
	t.Helper()
	s, err := Iniciar(d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Fechar() })
	return s
}

func pedirOK(t *testing.T, cli *http.Client, alvo string) {
	t.Helper()
	if err := pedir(cli, alvo); err != nil {
		t.Fatal(err)
	}
}

func pedir(cli *http.Client, alvo string) error {
	resp, err := cli.Get(alvo)
	if err != nil {
		return fmt.Errorf("GET via proxy: %w", err)
	}
	defer resp.Body.Close()
	corpo, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(corpo) != "ola do alvo" {
		return fmt.Errorf("resposta inesperada: %d %q", resp.StatusCode, corpo)
	}
	return nil
}

func TestConnectDireto(t *testing.T) {
	alvo := alvoTLS(t)
	s := iniciar(t, Direto{})
	if !strings.HasPrefix(s.Endereco(), "http://127.0.0.1:") {
		t.Fatalf("endereco = %q", s.Endereco())
	}
	pedirOK(t, clienteVia(t, alvo, s), alvo.URL)
}

// proxyAcimaFalso simula um proxy corporativo. Se usuario != "", exige Basic.
// preambulo e escrito logo apos o 200, na mesma escrita, para testar se o
// discador entrega os bytes que ficaram no buffer.
type proxyAcimaFalso struct {
	ln       net.Listener
	usuario  string
	senha    string
	preambul string
	pedidos  atomic.Int32
}

func novoProxyAcima(t *testing.T, usuario, senha, preambulo string) *proxyAcimaFalso {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &proxyAcimaFalso{ln: ln, usuario: usuario, senha: senha, preambul: preambulo}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.atender(c)
		}
	}()
	return p
}

func (p *proxyAcimaFalso) atender(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	p.pedidos.Add(1)
	if req.Method != http.MethodConnect {
		fmt.Fprint(c, "HTTP/1.1 405 Method Not Allowed\r\nContent-Length: 0\r\n\r\n")
		return
	}
	if p.usuario != "" {
		esperado := "Basic " + base64.StdEncoding.EncodeToString([]byte(p.usuario+":"+p.senha))
		if req.Header.Get("Proxy-Authorization") != esperado {
			fmt.Fprint(c, "HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic realm=\"x\"\r\nContent-Length: 0\r\n\r\n")
			return
		}
	}
	destino, err := net.Dial("tcp", req.Host)
	if err != nil {
		fmt.Fprint(c, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
		return
	}
	defer destino.Close()
	fmt.Fprint(c, "HTTP/1.1 200 Connection Established\r\n\r\n"+p.preambul)
	go func() { io.Copy(destino, br); destino.Close() }()
	io.Copy(c, destino)
}

func (p *proxyAcimaFalso) endereco() string { return p.ln.Addr().String() }

func TestProxyAcimaComLogin(t *testing.T) {
	alvo := alvoTLS(t)
	pa := novoProxyAcima(t, "u", "s", "")
	s := iniciar(t, ProxyAcima{Endereco: pa.endereco(), Usuario: "u", Senha: "s"})
	pedirOK(t, clienteVia(t, alvo, s), alvo.URL)
	if pa.pedidos.Load() == 0 {
		t.Fatal("proxy de cima nao foi usado")
	}
}

func TestProxyAcimaEntregaBytesDoBuffer(t *testing.T) {
	// alvo: eco TCP simples
	eco, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer eco.Close()
	go func() {
		for {
			c, err := eco.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	pa := novoProxyAcima(t, "", "", "PRE")
	c, err := ProxyAcima{Endereco: pa.endereco()}.DialContext(context.Background(), "tcp", eco.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 6)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "PREabc" {
		t.Fatalf("lido %q, queria PREabc", buf)
	}
}

func TestProxyAcimaSemLogin407(t *testing.T) {
	pa := novoProxyAcima(t, "u", "s", "")
	_, err := ProxyAcima{Endereco: pa.endereco()}.DialContext(context.Background(), "tcp", "exemplo.invalid:443")
	if !errors.Is(err, ErrProxyPedeLogin) {
		t.Fatalf("erro = %v, queria ErrProxyPedeLogin", err)
	}
	// senha errada tambem
	_, err = ProxyAcima{Endereco: pa.endereco(), Usuario: "u", Senha: "x"}.DialContext(context.Background(), "tcp", "exemplo.invalid:443")
	if !errors.Is(err, ErrProxyPedeLogin) {
		t.Fatalf("erro = %v, queria ErrProxyPedeLogin", err)
	}

	// pelo servidor: cliente recebe 502 (nao 407) e AoFalhar recebe o erro
	s := iniciar(t, ProxyAcima{Endereco: pa.endereco()})
	falhas := make(chan error, 1)
	s.AoFalhar(func(err error) { falhas <- err })
	status := connectBruto(t, s, "exemplo.invalid:443")
	if status != 502 {
		t.Fatalf("status = %d, queria 502", status)
	}
	select {
	case err := <-falhas:
		if !errors.Is(err, ErrProxyPedeLogin) {
			t.Fatalf("AoFalhar recebeu %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AoFalhar nao foi chamado")
	}
	if !errors.Is(s.UltimoErro(), ErrProxyPedeLogin) {
		t.Fatalf("UltimoErro = %v", s.UltimoErro())
	}
}

// connectBruto manda um CONNECT a mao e devolve o status.
func connectBruto(t *testing.T, s *Servidor, alvo string) int {
	t.Helper()
	return pedidoBruto(t, s, "CONNECT "+alvo+" HTTP/1.1\r\nHost: "+alvo+"\r\n\r\n")
}

func pedidoBruto(t *testing.T, s *Servidor, pedido string) int {
	t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(s.Endereco(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, pedido); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestMetodoGET405(t *testing.T) {
	s := iniciar(t, Direto{})
	if st := pedidoBruto(t, s, "GET http://exemplo.invalid/ HTTP/1.1\r\nHost: exemplo.invalid\r\n\r\n"); st != 405 {
		t.Fatalf("status = %d, queria 405", st)
	}
}

func TestConnectSemPorta400(t *testing.T) {
	s := iniciar(t, Direto{})
	if st := connectBruto(t, s, "exemplo.invalid"); st != 400 {
		t.Fatalf("status = %d, queria 400", st)
	}
}

type discadorContado struct {
	n   *atomic.Int32
	via Discador
}

func (d discadorContado) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	d.n.Add(1)
	return d.via.DialContext(ctx, network, addr)
}

func TestTrocarDiscador(t *testing.T) {
	alvo := alvoTLS(t)
	var n1, n2 atomic.Int32
	s := iniciar(t, discadorContado{&n1, Direto{}})
	pedirOK(t, clienteVia(t, alvo, s), alvo.URL)
	s.TrocarDiscador(discadorContado{&n2, Direto{}})
	pedirOK(t, clienteVia(t, alvo, s), alvo.URL)
	if n1.Load() != 1 || n2.Load() != 1 {
		t.Fatalf("contagens: antigo=%d novo=%d, queria 1 e 1", n1.Load(), n2.Load())
	}
}

func TestTrocarDiscadorConcorrente(t *testing.T) {
	alvo := alvoTLS(t)
	var n atomic.Int32
	s := iniciar(t, Direto{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); s.TrocarDiscador(discadorContado{&n, Direto{}}) }()
		cli := clienteVia(t, alvo, s)
		go func() {
			defer wg.Done()
			if err := pedir(cli, alvo.URL); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}

func TestFecharDerrubaTuneis(t *testing.T) {
	// alvo que aceita e nunca responde
	mudo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer mudo.Close()
	go func() {
		for {
			c, err := mudo.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	s, err := Iniciar(Direto{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("tcp", strings.TrimPrefix(s.Endereco(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", mudo.Addr(), mudo.Addr())
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("CONNECT: %v %v", resp, err)
	}
	if err := s.Fechar(); err != nil {
		t.Fatal(err)
	}
	// tunel deve cair: leitura termina (EOF/reset) antes do prazo
	if _, err := br.ReadByte(); err == nil {
		t.Fatal("tunel continuou aberto apos Fechar")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("tunel nao foi fechado (timeout)")
	}
	if _, err := net.DialTimeout("tcp", strings.TrimPrefix(s.Endereco(), "http://"), time.Second); err == nil {
		t.Fatal("listener ainda aceita apos Fechar")
	}
}

func TestOrigemLoopback(t *testing.T) {
	casos := map[string]bool{
		"127.0.0.1:5000":  true,
		"127.8.9.1:5000":  true,
		"[::1]:5000":      true,
		"192.168.0.10:80": false,
		"10.0.0.1:1":      false,
		"[fe80::1]:80":    false,
		"lixo":            false,
	}
	for a, quer := range casos {
		if got := origemLoopback(a); got != quer {
			t.Errorf("origemLoopback(%q) = %v, queria %v", a, got, quer)
		}
	}
}

// discadorTravado so retorna quando o ctx e cancelado.
type discadorTravado struct{ entrou chan struct{} }

func (d discadorTravado) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	close(d.entrou)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestFecharInterrompeDiscagem(t *testing.T) {
	d := discadorTravado{entrou: make(chan struct{})}
	s, err := Iniciar(d)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("tcp", strings.TrimPrefix(s.Endereco(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprint(c, "CONNECT exemplo.invalid:443 HTTP/1.1\r\nHost: exemplo.invalid:443\r\n\r\n")
	select {
	case <-d.entrou:
	case <-time.After(5 * time.Second):
		t.Fatal("discador nao foi chamado")
	}
	feito := make(chan struct{})
	go func() { s.Fechar(); close(feito) }()
	select {
	case <-feito:
	case <-time.After(3 * time.Second):
		t.Fatal("Fechar ficou esperando a discagem")
	}
}

// --- fix round 1 ---

func TestAoFalharBloqueadoNaoAtrasa502NemFechar(t *testing.T) {
	pa := novoProxyAcima(t, "u", "s", "")
	s, err := Iniciar(ProxyAcima{Endereco: pa.endereco()})
	if err != nil {
		t.Fatal(err)
	}
	solta := make(chan struct{})
	defer close(solta)
	s.AoFalhar(func(error) { <-solta })
	inicio := time.Now()
	if st := connectBruto(t, s, "exemplo.invalid:443"); st != 502 {
		t.Fatalf("status = %d", st)
	}
	if d := time.Since(inicio); d > 2*time.Second {
		t.Fatalf("502 demorou %v", d)
	}
	feito := make(chan struct{})
	go func() { s.Fechar(); close(feito) }()
	select {
	case <-feito:
	case <-time.After(3 * time.Second):
		t.Fatal("Fechar ficou preso no callback")
	}
}

func basic(u, p string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(u+":"+p))
}

func connectComAuth(t *testing.T, s *Servidor, alvo, auth string) *http.Response {
	t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(s.Endereco(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(5 * time.Second))
	pedido := "CONNECT " + alvo + " HTTP/1.1\r\nHost: " + alvo + "\r\n"
	if auth != "" {
		pedido += "Proxy-Authorization: " + auth + "\r\n"
	}
	io.WriteString(c, pedido+"\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestTokenExigido(t *testing.T) {
	alvo := alvoTLS(t)
	tok := NovoToken()
	if len(tok) < 40 || strings.ContainsAny(tok, "+/=") {
		t.Fatalf("token estranho: %q", tok)
	}
	if NovoToken() == tok {
		t.Fatal("tokens repetidos")
	}
	s, err := IniciarCom(Direto{}, Opcoes{Token: tok})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Fechar() })
	destino := strings.TrimPrefix(alvo.URL, "https://")

	for nome, auth := range map[string]string{
		"sem":           "",
		"errado":        basic("andarilho", tok+"x"),
		"usuario":       basic("outro", tok),
		"outro esquema": "Bearer " + tok,
	} {
		resp := connectComAuth(t, s, destino, auth)
		if resp.StatusCode != 407 {
			t.Errorf("%s: status %d, queria 407", nome, resp.StatusCode)
		}
		if got := resp.Header.Get("Proxy-Authenticate"); got != `Basic realm="andarilho"` {
			t.Errorf("%s: Proxy-Authenticate = %q", nome, got)
		}
	}
	if resp := connectComAuth(t, s, destino, basic("andarilho", tok)); resp.StatusCode != 200 {
		t.Fatalf("token certo: status %d", resp.StatusCode)
	}

	want := "http://andarilho:" + tok + "@" + strings.TrimPrefix(s.Endereco(), "http://")
	if s.URLComToken() != want {
		t.Fatalf("URLComToken = %q, queria %q", s.URLComToken(), want)
	}
	// cliente HTTP real com a URL com credencial
	u, _ := url.Parse(s.URLComToken())
	cli := alvo.Client()
	tr := cli.Transport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(u)
	cli.Transport = tr
	cli.Timeout = 10 * time.Second
	pedirOK(t, cli, alvo.URL)

	// sem token: URLComToken == Endereco
	s2 := iniciar(t, Direto{})
	if s2.URLComToken() != s2.Endereco() {
		t.Fatalf("sem token, URLComToken = %q", s2.URLComToken())
	}
}

func TestCabecalhoGrande400(t *testing.T) {
	s := iniciar(t, Direto{})
	grande := "CONNECT exemplo.invalid:443 HTTP/1.1\r\nHost: exemplo.invalid:443\r\nX-Lixo: " +
		strings.Repeat("a", 100<<10) + "\r\n\r\n"
	c, err := net.Dial("tcp", strings.TrimPrefix(s.Endereco(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	go io.WriteString(c, grande)
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 400 {
		t.Fatalf("status = %d, queria 400", resp.StatusCode)
	}
}

func TestTunelPassaDoLimiteDoCabecalho(t *testing.T) {
	eco, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer eco.Close()
	go func() {
		for {
			c, err := eco.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	s := iniciar(t, Direto{})
	c, err := net.Dial("tcp", strings.TrimPrefix(s.Endereco(), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", eco.Addr(), eco.Addr())
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("CONNECT: %v %v", resp, err)
	}
	dados := []byte(strings.Repeat("0123456789", 30<<10)) // 300 KiB
	go c.Write(dados)
	volta := make([]byte, len(dados))
	if _, err := io.ReadFull(br, volta); err != nil {
		t.Fatalf("eco: %v", err)
	}
	if string(volta) != string(dados) {
		t.Fatal("eco corrompido")
	}
}

func TestPortaInvalida400(t *testing.T) {
	s := iniciar(t, Direto{})
	for _, alvo := range []string{"exemplo.invalid:0", "exemplo.invalid:65536", "exemplo.invalid:abc", "exemplo.invalid:-1", ":443"} {
		if st := connectBruto(t, s, alvo); st != 400 {
			t.Errorf("%s: status %d, queria 400", alvo, st)
		}
	}
}

type discadorFalho struct{}

func (discadorFalho) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, errors.New("falhou")
}

func TestUltimoErroLimpa(t *testing.T) {
	alvo := alvoTLS(t)
	s := iniciar(t, discadorFalho{})
	connectBruto(t, s, "exemplo.invalid:443")
	if s.UltimoErro() == nil {
		t.Fatal("UltimoErro vazio apos falha")
	}
	s.TrocarDiscador(Direto{})
	if s.UltimoErro() != nil {
		t.Fatal("TrocarDiscador nao limpou UltimoErro")
	}
	s.TrocarDiscador(discadorFalho{})
	connectBruto(t, s, "exemplo.invalid:443")
	s.TrocarDiscador(Direto{})
	s.mu.Lock()
	s.ultimo = errors.New("velho")
	s.mu.Unlock()
	pedirOK(t, clienteVia(t, alvo, s), alvo.URL)
	if s.UltimoErro() != nil {
		t.Fatalf("discagem com sucesso nao limpou UltimoErro: %v", s.UltimoErro())
	}
}

func TestProxyAcimaNaoMostraSenha(t *testing.T) {
	p := ProxyAcima{Endereco: "proxy:8080", Usuario: "joao", Senha: "segredo123"}
	for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
		if out := fmt.Sprintf(f, p); strings.Contains(out, "segredo123") {
			t.Errorf("%s vaza senha: %s", f, out)
		}
	}
	if out := fmt.Sprintf("%+v", p); !strings.Contains(out, "proxy:8080") || !strings.Contains(out, "joao") {
		t.Errorf("%%+v perdeu endereco/usuario: %s", out)
	}
	if out := fmt.Sprintf("%v", &p); strings.Contains(out, "segredo123") {
		t.Errorf("ponteiro vaza senha: %s", out)
	}
}

func TestProxyAcima407InformaEsquema(t *testing.T) {
	pa := novoProxyAcima(t, "u", "s", "")
	_, err := ProxyAcima{Endereco: pa.endereco()}.DialContext(context.Background(), "tcp", "exemplo.invalid:443")
	if !errors.Is(err, ErrProxyPedeLogin) {
		t.Fatalf("erro = %v", err)
	}
	var el *ErroPedeLogin
	if !errors.As(err, &el) || len(el.Esquemas) != 1 || el.Esquemas[0] != "Basic" {
		t.Fatalf("esquemas: %#v (%v)", el, err)
	}
}

func TestAoConectarInformaTunel(t *testing.T) {
	alvo := alvoTLS(t)
	s := iniciar(t, Direto{})
	ch := make(chan Conexao, 4)
	s.AoConectar(func(c Conexao) { ch <- c })
	pedirOK(t, clienteVia(t, alvo, s), alvo.URL)
	select {
	case c := <-ch:
		if c.Err != nil || c.Alvo != strings.TrimPrefix(alvo.URL, "https://") {
			t.Fatalf("conexão = %+v", c)
		}
		if c.Enviados == 0 || c.Recebidos == 0 || c.Duracao < c.Discagem {
			t.Fatalf("sem bytes ou tempos: %+v", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AoConectar não foi chamado")
	}
}

func TestAoConectarInformaFalha(t *testing.T) {
	s := iniciar(t, discadorFalho{})
	ch := make(chan Conexao, 4)
	s.AoConectar(func(c Conexao) { ch <- c })
	connectBruto(t, s, "exemplo.invalido:443")
	select {
	case c := <-ch:
		if c.Err == nil || c.Alvo != "exemplo.invalido:443" {
			t.Fatalf("conexão = %+v", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AoConectar não foi chamado na falha")
	}
}

