package proxy

import (
	"context"
	"net"

	xproxy "golang.org/x/net/proxy"
)

// SOCKS5 disca pelo proxy SOCKS5 em Endereco (ex.: o SocksPort do Tor),
// resolvendo o nome do lado do proxy (como --socks5-hostname). É o ponto por
// onde o proxy local do plano 1 sai pelo Tor.
type SOCKS5 struct {
	Endereco string
}

func (s SOCKS5) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	d, err := xproxy.SOCKS5("tcp", s.Endereco, nil, xproxy.Direct)
	if err != nil {
		return nil, err
	}
	if cd, ok := d.(xproxy.ContextDialer); ok {
		return cd.DialContext(ctx, network, addr)
	}
	return d.Dial(network, addr)
}
