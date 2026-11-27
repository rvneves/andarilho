// Package proxy e o proxy HTTP local (so CONNECT) que o Claude Code usa via
// HTTPS_PROXY. Cada tunel sai pelo Discador atual (direto, proxy de cima,
// e no plano 2 SSH/WireGuard/Tor).
package proxy

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

const (
	timeoutPedido  = 15 * time.Second // ler o CONNECT do cliente
	timeoutDestino = 30 * time.Second // discar o destino
	maxCabecalho   = 64 << 10         // teto do pedido CONNECT (linha + cabecalhos)

	usuarioToken = "andarilho"
)

// Opcoes configura o Servidor.
//
// Token, quando nao vazio, passa a exigir em todo CONNECT o cabecalho
// Proxy-Authorization: Basic base64("andarilho:"+Token). Sem ele, ou com
// valor errado, o cliente local recebe 407 com
// Proxy-Authenticate: Basic realm="andarilho". Isso impede que outros
// usuarios da mesma maquina (RDS, maquina compartilhada) usem o tunel e as
// credenciais do proxy de cima. Gere com NovoToken e entregue URLComToken
// ao cliente.
type Opcoes struct {
	Token string
}

// NovoToken gera 32 bytes aleatorios em base64url sem padding (seguro para
// ir na URL do proxy).
func NovoToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("proxy: sem fonte aleatoria: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Servidor e o proxy local. Escuta so em 127.0.0.1 e recusa origem
// nao-loopback.
//
// Falhas de discagem: o cliente recebe sempre 502 (um 407 do proxy de cima
// NAO e repassado ao Claude Code). O erro original, ex. ErrProxyPedeLogin,
// fica em UltimoErro() e e entregue ao callback registrado com AoFalhar,
// para quem chamou (Task 12) pedir credenciais e trocar o discador.
// O 407 que o Servidor manda por falta de Opcoes.Token e outra coisa: e a
// autenticacao do proprio proxy local.
type Servidor struct {
	ln     net.Listener
	token  string
	auth   string          // Proxy-Authorization esperado; "" = sem token
	ctx    context.Context // cancelado por Fechar; interrompe discagens
	cancel context.CancelFunc

	mu       sync.Mutex
	discador Discador
	aoFalhar func(error)
	aoConec  func(Conexao)
	ultimo   error
	conns    map[net.Conn]struct{}
	fechado  bool

	wg sync.WaitGroup
}

// Conexao descreve um CONNECT atendido, para o registro do --debug.
// Alvo é host:porta (sem credenciais). Discagem é o tempo até o destino
// responder; Duracao vai do pedido ao fim do túnel. Enviados/Recebidos são
// os bytes do cliente para o destino e de volta. Err != nil: a discagem
// falhou (o cliente recebeu 502).
type Conexao struct {
	Alvo                string
	Discagem, Duracao   time.Duration
	Enviados, Recebidos int64
	Err                 error
}

// AoConectar registra f para ser chamada (em outra goroutine) no fim de
// cada túnel e em cada discagem que falhar.
func (s *Servidor) AoConectar(f func(Conexao)) {
	s.mu.Lock()
	s.aoConec = f
	s.mu.Unlock()
}

func (s *Servidor) conectou(c Conexao) {
	s.mu.Lock()
	f := s.aoConec
	s.mu.Unlock()
	if f != nil {
		go f(c)
	}
}

// Iniciar abre o listener em 127.0.0.1:0, sem token, e comeca a atender.
func Iniciar(d Discador) (*Servidor, error) { return IniciarCom(d, Opcoes{}) }

// IniciarCom e Iniciar com Opcoes. O token vale desde o primeiro accept (nao
// ha janela sem autenticacao) e nao muda durante a vida do Servidor.
func IniciarCom(d Discador, o Opcoes) (*Servidor, error) {
	if d == nil {
		return nil, errors.New("proxy: discador nil")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Servidor{ln: ln, discador: d, conns: make(map[net.Conn]struct{}), token: o.Token}
	if o.Token != "" {
		s.auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(usuarioToken+":"+o.Token))
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.wg.Add(1)
	go s.aceitar()
	return s, nil
}

// Endereco devolve http://127.0.0.1:<porta> (sem credencial).
func (s *Servidor) Endereco() string { return "http://" + s.ln.Addr().String() }

// URLComToken devolve http://andarilho:<token>@127.0.0.1:<porta>, pronto
// para HTTPS_PROXY, ou Endereco() quando o Servidor nao tem token.
// Contem segredo: nao logar.
func (s *Servidor) URLComToken() string {
	if s.token == "" {
		return s.Endereco()
	}
	return "http://" + usuarioToken + ":" + s.token + "@" + s.ln.Addr().String()
}

// TrocarDiscador vale para os proximos CONNECT; tuneis abertos seguem como
// estao. Limpa UltimoErro. Seguro para uso concorrente.
func (s *Servidor) TrocarDiscador(d Discador) {
	if d == nil {
		return
	}
	s.mu.Lock()
	s.discador = d
	s.ultimo = nil
	s.mu.Unlock()
}

// AoFalhar registra f para receber cada erro de discagem. f roda numa
// goroutine propria, depois que o cliente ja recebeu o 502, e pode bloquear
// (ex. pedir senha) sem travar o cliente nem Fechar. Falhas simultaneas
// chamam f em paralelo: quem registra deve deduplicar. nil desliga.
func (s *Servidor) AoFalhar(f func(error)) {
	s.mu.Lock()
	s.aoFalhar = f
	s.mu.Unlock()
}

// UltimoErro devolve o erro da ultima discagem que falhou. Volta a nil
// numa discagem bem-sucedida e em TrocarDiscador.
func (s *Servidor) UltimoErro() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ultimo
}

// Fechar fecha o listener, interrompe discagens e derruba todos os tuneis
// ativos. Idempotente. Nao espera callbacks de AoFalhar.
func (s *Servidor) Fechar() error {
	s.mu.Lock()
	if s.fechado {
		s.mu.Unlock()
		return nil
	}
	s.fechado = true
	s.cancel()
	err := s.ln.Close()
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return err
}

// registrar guarda c para Fechar; false se o servidor ja fechou.
func (s *Servidor) registrar(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fechado {
		return false
	}
	s.conns[c] = struct{}{}
	return true
}

func (s *Servidor) esquecer(c net.Conn) {
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
}

func (s *Servidor) aceitar() {
	defer s.wg.Done()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if !origemLoopback(c.RemoteAddr().String()) {
			c.Close()
			continue
		}
		if !s.registrar(c) {
			c.Close()
			return
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.esquecer(c)
			defer c.Close()
			s.atender(c)
		}()
	}
}

func origemLoopback(addr string) bool {
	ap, err := netip.ParseAddrPort(addr)
	if err != nil {
		return false
	}
	return ap.Addr().Unmap().IsLoopback()
}

func responder(c net.Conn, status int, extras ...string) {
	h := ""
	for _, e := range extras {
		h += e + "\r\n"
	}
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\n%sContent-Length: 0\r\nConnection: close\r\n\r\n",
		status, http.StatusText(status), h)
}

// portaValida: so digitos, 1..65535.
func portaValida(p string) bool {
	n, err := strconv.ParseUint(p, 10, 16)
	return err == nil && n > 0
}

func (s *Servidor) atender(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(timeoutPedido))
	// o limite vale so para ler o pedido; o tunel usa c direto
	br := bufio.NewReader(&io.LimitedReader{R: c, N: maxCabecalho})
	req, err := http.ReadRequest(br)
	if err != nil {
		responder(c, http.StatusBadRequest)
		return
	}
	if req.Method != http.MethodConnect {
		responder(c, http.StatusMethodNotAllowed)
		return
	}
	if s.auth != "" {
		got := req.Header.Get("Proxy-Authorization")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.auth)) != 1 {
			responder(c, http.StatusProxyAuthRequired, `Proxy-Authenticate: Basic realm="`+usuarioToken+`"`)
			return
		}
	}
	alvo := req.Host
	if host, porta, err := net.SplitHostPort(alvo); err != nil || host == "" || !portaValida(porta) {
		responder(c, http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	d := s.discador
	s.mu.Unlock()

	ini := time.Now()
	ctx, cancel := context.WithTimeout(s.ctx, timeoutDestino)
	destino, err := d.DialContext(ctx, "tcp", alvo)
	cancel()
	discagem := time.Since(ini)
	if err != nil {
		if s.ctx.Err() != nil {
			return // servidor fechando: nao e falha do discador
		}
		responder(c, http.StatusBadGateway)
		s.falhou(err)
		s.conectou(Conexao{Alvo: alvo, Discagem: discagem, Duracao: discagem, Err: err})
		return
	}
	s.mu.Lock()
	s.ultimo = nil
	s.mu.Unlock()
	defer destino.Close()
	if !s.registrar(destino) {
		return
	}
	defer s.esquecer(destino)

	c.SetReadDeadline(time.Time{})
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	// bytes que o cliente ja mandou junto com o CONNECT (ex. ClientHello)
	var pendentes int64
	if n := br.Buffered(); n > 0 {
		pend, _ := br.Peek(n)
		if _, err := destino.Write(pend); err != nil {
			return
		}
		pendentes = int64(n)
	}
	enviados, recebidos := tunel(c, destino)
	s.conectou(Conexao{Alvo: alvo, Discagem: discagem, Duracao: time.Since(ini),
		Enviados: enviados + pendentes, Recebidos: recebidos})
}

func (s *Servidor) falhou(err error) {
	s.mu.Lock()
	s.ultimo = err
	f := s.aoFalhar
	s.mu.Unlock()
	if f != nil {
		go f(err) // fora do wg: callback lento nao segura Fechar
	}
}

// tunel copia nos dois sentidos. Fim normal de um sentido meio-fecha o
// destino (CloseWrite); erro de copia fecha os dois lados de vez. Com os
// dois sentidos acabados, fecha tudo.
// Devolve os bytes copiados de a para b e de b para a.
func tunel(a, b net.Conn) (aParaB, bParaA int64) {
	var wg sync.WaitGroup
	wg.Add(2)
	copiar := func(dst, src net.Conn, n *int64) {
		defer wg.Done()
		var err error
		if *n, err = io.Copy(dst, src); err != nil {
			dst.Close()
			src.Close()
			return
		}
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		} else {
			dst.Close()
		}
	}
	go copiar(a, b, &bParaA)
	go copiar(b, a, &aParaB)
	wg.Wait()
	a.Close()
	b.Close()
	return aParaB, bParaA
}
