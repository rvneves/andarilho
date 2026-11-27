package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Discador abre a conexao TCP ate o destino de um CONNECT. E o ponto de
// extensao do plano 2 (SSH, WireGuard, Tor).
type Discador interface {
	DialContext(ctx context.Context, network, addr string) (net.Conn, error)
}

// ErrProxyPedeLogin: o proxy de cima respondeu 407 (sem credencial ou
// credencial recusada). O erro devolvido e um *ErroPedeLogin, que satisfaz
// errors.Is(err, ErrProxyPedeLogin).
var ErrProxyPedeLogin = errors.New("proxy: o proxy de cima pede usuario e senha")

// ErroPedeLogin detalha um 407 do proxy de cima. Esquemas lista os esquemas
// de Proxy-Authenticate (ex. "Basic", "NTLM", "Negotiate") na ordem recebida;
// so Basic e suportado por ProxyAcima.
type ErroPedeLogin struct {
	Esquemas []string
}

func (e *ErroPedeLogin) Error() string {
	if len(e.Esquemas) == 0 {
		return ErrProxyPedeLogin.Error()
	}
	return ErrProxyPedeLogin.Error() + " (esquemas: " + strings.Join(e.Esquemas, ", ") + ")"
}

func (e *ErroPedeLogin) Unwrap() error { return ErrProxyPedeLogin }

func esquemas(h http.Header) []string {
	var out []string
	for _, v := range h.Values("Proxy-Authenticate") {
		if campos := strings.Fields(v); len(campos) > 0 {
			out = append(out, strings.TrimSuffix(campos[0], ","))
		}
	}
	return out
}

const (
	timeoutDial      = 10 * time.Second
	timeoutHandshake = 15 * time.Second
)

// Direto conecta no destino sem intermediario. Resolver, quando nao nil,
// faz o dial (ex.: doh.Resolvedor.DialContext); nil usa net.Dialer.
type Direto struct {
	Resolver func(ctx context.Context, network, addr string) (net.Conn, error)
}

func (d Direto) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if d.Resolver != nil {
		return d.Resolver(ctx, network, addr)
	}
	nd := net.Dialer{Timeout: timeoutDial}
	return nd.DialContext(ctx, network, addr)
}

// ProxyAcima sai pelo proxy HTTP do sistema (Endereco = host:porta), com
// Proxy-Authorization Basic quando Usuario != "".
type ProxyAcima struct {
	Endereco, Usuario, Senha string
}

// String e GoString omitem a senha, para que %v, %+v e %#v nao a mostrem.
func (p ProxyAcima) String() string {
	return fmt.Sprintf("ProxyAcima{Endereco:%s Usuario:%s Senha:%s}", p.Endereco, p.Usuario, oculta(p.Senha))
}

func (p ProxyAcima) GoString() string {
	return fmt.Sprintf("proxy.ProxyAcima{Endereco:%q, Usuario:%q, Senha:%q}", p.Endereco, p.Usuario, oculta(p.Senha))
}

func oculta(s string) string {
	if s == "" {
		return ""
	}
	return "***"
}

func (p ProxyAcima) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	nd := net.Dialer{Timeout: timeoutDial}
	c, err := nd.DialContext(ctx, "tcp", p.Endereco)
	if err != nil {
		return nil, fmt.Errorf("proxy: conectar no proxy de cima %s: %w", p.Endereco, err)
	}
	prazo := time.Now().Add(timeoutHandshake)
	if d, ok := ctx.Deadline(); ok && d.Before(prazo) {
		prazo = d
	}
	c.SetDeadline(prazo)
	// cancelamento do ctx interrompe o handshake
	parar := context.AfterFunc(ctx, func() { c.SetDeadline(time.Unix(1, 0)) })
	conn, err := p.handshake(c, addr)
	if !parar() || err != nil {
		c.Close()
		if err == nil {
			err = ctx.Err()
		}
		return nil, err
	}
	c.SetDeadline(time.Time{})
	return conn, nil
}

func (p ProxyAcima) handshake(c net.Conn, addr string) (net.Conn, error) {
	req := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: addr},
		Host:   addr,
		Header: make(http.Header),
	}
	if p.Usuario != "" {
		cred := base64.StdEncoding.EncodeToString([]byte(p.Usuario + ":" + p.Senha))
		req.Header.Set("Proxy-Authorization", "Basic "+cred)
	}
	if err := req.Write(c); err != nil {
		return nil, fmt.Errorf("proxy: enviar CONNECT ao proxy de cima: %w", err)
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		return nil, fmt.Errorf("proxy: resposta do proxy de cima: %w", err)
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusProxyAuthRequired:
		return nil, &ErroPedeLogin{Esquemas: esquemas(resp.Header)}
	default:
		return nil, fmt.Errorf("proxy: proxy de cima recusou CONNECT %s: %s", addr, resp.Status)
	}
	if br.Buffered() > 0 {
		// bytes do destino que vieram colados no 200
		return &connComBuffer{Conn: c, r: br}, nil
	}
	return c, nil
}

// connComBuffer le primeiro o que ficou no bufio.Reader do handshake.
type connComBuffer struct {
	net.Conn
	r *bufio.Reader
}

func (c *connComBuffer) Read(b []byte) (int, error) { return c.r.Read(b) }

func (c *connComBuffer) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Conn.Close()
}
