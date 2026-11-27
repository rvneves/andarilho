package doh

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// servidorFalso responde consultas DoH: ipv4 para A, ipv6 (se valido) para AAAA.
func servidorFalso(t *testing.T, rcode dnsmessage.RCode, v4, v6 string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.Header.Get("Content-Type") != "application/dns-message" {
			http.Error(w, "ruim", http.StatusBadRequest)
			return
		}
		corpo, _ := io.ReadAll(req.Body)
		var p dnsmessage.Parser
		h, err := p.Start(corpo)
		if err != nil {
			http.Error(w, "ruim", http.StatusBadRequest)
			return
		}
		q, err := p.Question()
		if err != nil {
			http.Error(w, "ruim", http.StatusBadRequest)
			return
		}
		b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true, RCode: rcode})
		b.EnableCompression()
		_ = b.StartQuestions()
		_ = b.Question(q)
		if rcode == dnsmessage.RCodeSuccess {
			_ = b.StartAnswers()
			hd := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 60}
			if q.Type == dnsmessage.TypeA && v4 != "" {
				a := netip.MustParseAddr(v4).As4()
				_ = b.AResource(hd, dnsmessage.AResource{A: a})
			}
			if q.Type == dnsmessage.TypeAAAA && v6 != "" {
				a := netip.MustParseAddr(v6).As16()
				_ = b.AAAAResource(hd, dnsmessage.AAAAResource{AAAA: a})
			}
		}
		out, _ := b.Finish()
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestResolverA(t *testing.T) {
	srv := servidorFalso(t, dnsmessage.RCodeSuccess, "160.79.104.10", "")
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	ips, err := r.Resolver(context.Background(), "api.anthropic.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 || ips[0] != netip.MustParseAddr("160.79.104.10") {
		t.Fatalf("ips = %v", ips)
	}
}

func TestIPv4Antes(t *testing.T) {
	srv := servidorFalso(t, dnsmessage.RCodeSuccess, "1.2.3.4", "2001:db8::1")
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	ips, err := r.Resolver(context.Background(), "x.example.com")
	if err != nil || len(ips) != 2 || !ips[0].Is4() || !ips[1].Is6() {
		t.Fatalf("ips = %v err = %v", ips, err)
	}
}

func TestPrimeiroFalhaUsaSegundo(t *testing.T) {
	ruim := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "quebrado", http.StatusInternalServerError)
	}))
	t.Cleanup(ruim.Close)
	bom := servidorFalso(t, dnsmessage.RCodeSuccess, "10.0.0.7", "")
	// o cliente do servidor bom confia no certificado de teste (o mesmo para ambos)
	r := Resolvedor{Servidores: []string{ruim.URL, bom.URL}, Cli: bom.Client()}
	ips, err := r.Resolver(context.Background(), "a.example.com")
	if err != nil || len(ips) != 1 || ips[0] != netip.MustParseAddr("10.0.0.7") {
		t.Fatalf("ips = %v err = %v", ips, err)
	}
}

func TestNXDOMAIN(t *testing.T) {
	srv := servidorFalso(t, dnsmessage.RCodeNameError, "", "")
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	_, err := r.Resolver(context.Background(), "nao-existe.example.com")
	if err == nil || !strings.Contains(err.Error(), "nao-existe.example.com") {
		t.Fatalf("err = %v", err)
	}
}

func TestIPLiteralSemConsulta(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { n.Add(1) }))
	t.Cleanup(srv.Close)
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	ips, err := r.Resolver(context.Background(), "9.9.9.9")
	if err != nil || len(ips) != 1 || ips[0] != netip.MustParseAddr("9.9.9.9") || n.Load() != 0 {
		t.Fatalf("ips = %v err = %v n = %d", ips, err, n.Load())
	}
}

func TestRespostaDeOutroNomeRejeitada(t *testing.T) {
	// servidor que responde sempre outro nome
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		corpo, _ := io.ReadAll(req.Body)
		var p dnsmessage.Parser
		h, _ := p.Start(corpo)
		q, _ := p.Question()
		b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true})
		_ = b.StartQuestions()
		_ = b.Question(q)
		_ = b.StartAnswers()
		_ = b.AResource(dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("outro.example.net."), Class: dnsmessage.ClassINET, TTL: 1},
			dnsmessage.AResource{A: [4]byte{6, 6, 6, 6}})
		out, _ := b.Finish()
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	if ips, err := r.Resolver(context.Background(), "a.example.com"); err == nil {
		t.Fatalf("esperava erro, veio %v", ips)
	}
}

func TestDialContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err == nil {
			c.Close()
		}
	}()
	srv := servidorFalso(t, dnsmessage.RCodeSuccess, "127.0.0.1", "")
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, porta, _ := net.SplitHostPort(ln.Addr().String())
	c, err := r.DialContext(ctx, "tcp", "api.example.com:"+porta)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

// servidorRespostas responde A com os recursos montados por f (owner/cname livres).
func servidorRespostas(t *testing.T, f func(b *dnsmessage.Builder, q dnsmessage.Question)) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		corpo, _ := io.ReadAll(req.Body)
		var p dnsmessage.Parser
		h, _ := p.Start(corpo)
		q, _ := p.Question()
		b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true})
		_ = b.StartQuestions()
		_ = b.Question(q)
		_ = b.StartAnswers()
		if q.Type == dnsmessage.TypeA {
			f(&b, q)
		}
		out, _ := b.Finish()
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCNAMESeguido(t *testing.T) {
	srv := servidorRespostas(t, func(b *dnsmessage.Builder, q dnsmessage.Question) {
		alvo := dnsmessage.MustNewName("cdn.example.net.")
		_ = b.CNAMEResource(dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 1}, dnsmessage.CNAMEResource{CNAME: alvo})
		_ = b.AResource(dnsmessage.ResourceHeader{Name: alvo, Class: dnsmessage.ClassINET, TTL: 1}, dnsmessage.AResource{A: [4]byte{5, 6, 7, 8}})
	})
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	ips, err := r.Resolver(context.Background(), "www.example.com")
	if err != nil || len(ips) != 1 || ips[0] != netip.MustParseAddr("5.6.7.8") {
		t.Fatalf("ips = %v err = %v", ips, err)
	}
}

func TestCNAMEOwnerSemRelacaoRejeitado(t *testing.T) {
	srv := servidorRespostas(t, func(b *dnsmessage.Builder, q dnsmessage.Question) {
		_ = b.CNAMEResource(dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 1}, dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("cdn.example.net.")})
		_ = b.AResource(dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("evil.example.org."), Class: dnsmessage.ClassINET, TTL: 1}, dnsmessage.AResource{A: [4]byte{6, 6, 6, 6}})
	})
	r := Resolvedor{Servidores: []string{srv.URL}, Cli: srv.Client()}
	if ips, err := r.Resolver(context.Background(), "www.example.com"); err == nil {
		t.Fatalf("esperava erro, veio %v", ips)
	}
}
