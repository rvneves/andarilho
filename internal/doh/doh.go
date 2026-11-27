// Package doh resolve nomes por DNS sobre HTTPS (RFC 8484), usado quando o DNS
// local falha ou e adulterado.
package doh

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	maxResposta     = 64 << 10
	timeoutServidor = 5 * time.Second
	timeoutDial     = 5 * time.Second
	maxSaltosCNAME  = 8
)

// ServidoresPadrao usa IPs fixos (certificados validos para esses IPs), para nao
// depender de DNS para chegar ao DoH.
var ServidoresPadrao = []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"}

// Resolvedor consulta servidores DoH em ordem. Cli e opcional (injetavel em testes).
type Resolvedor struct {
	Servidores []string
	Cli        *http.Client
}

var (
	cliPadraoOnce sync.Once
	cliPadrao     *http.Client
)

// clientePadrao nao usa proxy nem DNS do sistema: o host da URL e um IP.
func clientePadrao() *http.Client {
	cliPadraoOnce.Do(func() {
		cliPadrao = &http.Client{Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         (&net.Dialer{Timeout: timeoutServidor}).DialContext,
			TLSHandshakeTimeout: timeoutServidor,
			ForceAttemptHTTP2:   true,
		}}
	})
	return cliPadrao
}

func (r Resolvedor) servidores() []string {
	if len(r.Servidores) == 0 {
		return ServidoresPadrao
	}
	return r.Servidores
}

func (r Resolvedor) cli() *http.Client {
	if r.Cli != nil {
		return r.Cli
	}
	return clientePadrao()
}

// Resolver devolve os IPs de host (IPv4 antes de IPv6).
func (r Resolvedor) Resolver(ctx context.Context, host string) ([]netip.Addr, error) {
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return []netip.Addr{a.Unmap()}, nil
	}
	var erros []error
	for _, srv := range r.servidores() {
		if ctx.Err() != nil {
			erros = append(erros, ctx.Err())
			break
		}
		ips, err := r.viaServidor(ctx, srv, host)
		if err == nil {
			return ips, nil
		}
		erros = append(erros, fmt.Errorf("%s: %w", srv, err))
	}
	return nil, fmt.Errorf("doh: resolver %q: %w", host, errors.Join(erros...))
}

func (r Resolvedor) viaServidor(ctx context.Context, srv, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, timeoutServidor)
	defer cancel()
	tipos := []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}
	ips := make([][]netip.Addr, len(tipos))
	errs := make([]error, len(tipos))
	var wg sync.WaitGroup
	for i, t := range tipos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ips[i], errs[i] = r.consulta(ctx, srv, host, t)
		}()
	}
	wg.Wait()
	todos := append(ips[0], ips[1]...)
	if len(todos) > 0 {
		return todos, nil
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("sem enderecos para %s", host)
}

func (r Resolvedor) consulta(ctx context.Context, srv, host string, tipo dnsmessage.Type) ([]netip.Addr, error) {
	nome, err := dnsmessage.NewName(strings.TrimSuffix(host, ".") + ".")
	if err != nil {
		return nil, err
	}
	var idb [2]byte
	if _, err := rand.Read(idb[:]); err != nil {
		return nil, err
	}
	id := binary.BigEndian.Uint16(idb[:])
	q := dnsmessage.Question{Name: nome, Type: tipo, Class: dnsmessage.ClassINET}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: id, RecursionDesired: true})
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(q); err != nil {
		return nil, err
	}
	msg, err := b.Finish()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv, bytes.NewReader(msg))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := r.cli().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, maxResposta+1))
	if err != nil {
		return nil, err
	}
	if len(corpo) > maxResposta {
		return nil, errors.New("resposta grande demais")
	}
	var p dnsmessage.Parser
	h, err := p.Start(corpo)
	if err != nil {
		return nil, err
	}
	if !h.Response || h.ID != id {
		return nil, errors.New("resposta nao corresponde a consulta")
	}
	if h.RCode != dnsmessage.RCodeSuccess {
		return nil, fmt.Errorf("%s (%v)", host, h.RCode)
	}
	rq, err := p.Question()
	if err != nil || !strings.EqualFold(rq.Name.String(), nome.String()) || rq.Type != tipo || rq.Class != dnsmessage.ClassINET {
		return nil, errors.New("pergunta da resposta diferente da enviada")
	}
	if err := p.SkipAllQuestions(); err != nil {
		return nil, err
	}
	type rr struct {
		dono  string
		cname string
		ip    netip.Addr
	}
	var rrs []rr
	for {
		ah, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			break
		}
		if err != nil {
			return nil, err
		}
		dono := strings.ToLower(ah.Name.String())
		switch {
		case ah.Class != dnsmessage.ClassINET:
			err = p.SkipAnswer()
		case ah.Type == dnsmessage.TypeCNAME:
			var c dnsmessage.CNAMEResource
			if c, err = p.CNAMEResource(); err == nil {
				rrs = append(rrs, rr{dono: dono, cname: strings.ToLower(c.CNAME.String())})
			}
		case ah.Type == tipo && tipo == dnsmessage.TypeA:
			var a dnsmessage.AResource
			if a, err = p.AResource(); err == nil {
				rrs = append(rrs, rr{dono: dono, ip: netip.AddrFrom4(a.A)})
			}
		case ah.Type == tipo && tipo == dnsmessage.TypeAAAA:
			var a dnsmessage.AAAAResource
			if a, err = p.AAAAResource(); err == nil {
				rrs = append(rrs, rr{dono: dono, ip: netip.AddrFrom16(a.AAAA)})
			}
		default:
			err = p.SkipAnswer()
		}
		if err != nil {
			return nil, err
		}
	}
	// nomes aceitos: a pergunta e alvos de CNAME encadeados a partir dela
	aceitos := map[string]bool{strings.ToLower(nome.String()): true}
	for range maxSaltosCNAME {
		cresceu := false
		for _, x := range rrs {
			if x.cname != "" && aceitos[x.dono] && !aceitos[x.cname] {
				aceitos[x.cname] = true
				cresceu = true
			}
		}
		if !cresceu {
			break
		}
	}
	var out []netip.Addr
	for _, x := range rrs {
		if x.cname == "" && aceitos[x.dono] {
			out = append(out, x.ip)
		}
	}
	return out, nil
}

// DialContext resolve o host de addr por DoH e conecta no primeiro IP que responder.
func (r Resolvedor) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, porta, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := r.Resolver(ctx, host)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	var erros []error
	for _, ip := range ips {
		// teto por IP: um IP sem resposta nao consome o prazo inteiro
		dctx, cancel := context.WithTimeout(ctx, timeoutDial)
		c, err := d.DialContext(dctx, network, net.JoinHostPort(ip.String(), porta))
		cancel()
		if err == nil {
			return c, nil
		}
		erros = append(erros, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("doh: conectar %s: %w", addr, errors.Join(erros...))
}
