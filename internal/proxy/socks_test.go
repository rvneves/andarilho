package proxy

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// servidorSOCKS5DeTeste sobe um SOCKS5 minimo (sem auth, so CONNECT) e
// devolve o endereco. Liga cada CONNECT ao destino pedido e copia nos dois
// sentidos.
func servidorSOCKS5DeTeste(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go atenderSOCKS(c)
		}
	}()
	return ln.Addr().String()
}

func atenderSOCKS(c net.Conn) {
	defer c.Close()
	buf := make([]byte, 262)
	// greeting: ver, nmethods, methods...
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		return
	}
	n := int(buf[1])
	io.ReadFull(c, buf[:n])
	c.Write([]byte{0x05, 0x00}) // sem autenticacao
	// request: ver cmd rsv atyp ...
	if _, err := io.ReadFull(c, buf[:4]); err != nil {
		return
	}
	atyp := buf[3]
	var host string
	switch atyp {
	case 0x01:
		io.ReadFull(c, buf[:4])
		host = net.IP(buf[:4]).String()
	case 0x03:
		io.ReadFull(c, buf[:1])
		l := int(buf[0])
		io.ReadFull(c, buf[:l])
		host = string(buf[:l])
	}
	var porta uint16
	io.ReadFull(c, buf[:2])
	porta = binary.BigEndian.Uint16(buf[:2])
	destino, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(int(porta))))
	if err != nil {
		c.Write([]byte{0x05, 0x01, 0, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer destino.Close()
	c.Write([]byte{0x05, 0x00, 0, 0x01, 0, 0, 0, 0, 0, 0}) // sucesso
	go io.Copy(destino, c)
	io.Copy(c, destino)
}

func TestSOCKS5AlcancaODestino(t *testing.T) {
	alvo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "pelo socks")
	}))
	defer alvo.Close()
	socksAddr := servidorSOCKS5DeTeste(t)
	d := SOCKS5{Endereco: socksAddr}
	conn, err := d.DialContext(context.Background(), "tcp", strings.TrimPrefix(alvo.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	b, _ := io.ReadAll(conn)
	if !strings.Contains(string(b), "pelo socks") {
		t.Fatalf("resposta: %q", b)
	}
}
