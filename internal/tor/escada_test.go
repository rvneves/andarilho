package tor

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// fonteTorFalso: um "tor" que lê o torrc (-f), descobre o transporte e
// escreve o log de bootstrap. Completa até 100% só se o transporte estiver
// em TOR_FALSO_OK; senão encerra sem 100% (subir vê EOF e falha rápido).
const fonteTorFalso = `package main

import (
	"fmt"
	"net"
	"os"
	"strings"
)

func main() {
	var torrc string
	for i, a := range os.Args {
		if a == "-f" && i+1 < len(os.Args) {
			torrc = os.Args[i+1]
		}
	}
	b, _ := os.ReadFile(torrc)
	s := string(b)
	transporte := "direto"
	if strings.Contains(s, "ClientTransportPlugin obfs4") {
		transporte = "obfs4"
	}
	if strings.Contains(s, "ClientTransportPlugin snowflake") {
		transporte = "snowflake"
	}
	ok := false
	for _, t := range strings.Split(os.Getenv("TOR_FALSO_OK"), ",") {
		if t == transporte {
			ok = true
		}
	}
	fmt.Println("Nov 26 [notice] Bootstrapped 10% (conn): Connecting")
	if ok {
		// SocksPort auto: o tor escolhe a porta, abre o listener e anuncia no
		// log ANTES de 100% — como o Tor de verdade. O teste prova que subir
		// usa essa porta e que o listener aceita conexao.
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(1)
		}
		fmt.Printf("Nov 26 [notice] Opened Socks listener connection (ready) on %s\n", ln.Addr().String())
		fmt.Println("Nov 26 [notice] Bootstrapped 100% (done): Done")
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}
}
`

func torFalso(t *testing.T, ok map[string]bool) Bins {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "torfalso.go")
	if err := os.WriteFile(src, []byte(fonteTorFalso), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "torfalso.exe")
	out, err := exec.Command("go", "build", "-o", exe, src).CombinedOutput()
	if err != nil {
		t.Fatalf("build do tor falso: %v\n%s", err, out)
	}
	lista := ""
	for k, v := range ok {
		if v {
			lista += k + ","
		}
	}
	t.Setenv("TOR_FALSO_OK", lista)
	return Bins{Tor: exe, Lyrebird: exe, GeoIP: exe}
}

func TestConectarUsaODegrauQueBootstrapa(t *testing.T) {
	bins := torFalso(t, map[string]bool{"direto": false, "obfs4": true})
	c, err := Conectar(context.Background(), bins, t.TempDir(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Parar()
	if c.Transporte != "obfs4" {
		t.Fatalf("transporte=%s", c.Transporte)
	}
	if c.SocksAddr == "" {
		t.Fatal("sem endereco SOCKS")
	}
}

func TestConectarMantemProcessoVivoAposRetornar(t *testing.T) {
	bins := torFalso(t, map[string]bool{"direto": true})
	c, err := Conectar(context.Background(), bins, t.TempDir(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Parar()
	// o tor devolvido tem de continuar vivo: o SocksPort deve aceitar conexão.
	conn, err := net.DialTimeout("tcp", c.SocksAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("SocksAddr morto logo apos Conectar (processo foi morto?): %v", err)
	}
	conn.Close()
}

func TestConectarFalhaQuandoNenhumBootstrapa(t *testing.T) {
	bins := torFalso(t, map[string]bool{"direto": false, "obfs4": false, "snowflake": false})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := Conectar(ctx, bins, t.TempDir(), nil, false); !errors.Is(err, ErrNaoConectou) {
		t.Fatalf("esperava ErrNaoConectou, veio %v", err)
	}
}

func TestConectarPulaDiretoQuandoInseguro(t *testing.T) {
	// direto bootstraparia, mas numa rede que inspeciona/bloqueia o Tor
	// direto e inutil (bad CERTS cell): pularDireto=true deve ir ao obfs4.
	bins := torFalso(t, map[string]bool{"direto": true, "obfs4": true})
	c, err := Conectar(context.Background(), bins, t.TempDir(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Parar()
	if c.Transporte != "obfs4" {
		t.Fatalf("com pularDireto deveria usar obfs4, veio %s", c.Transporte)
	}
}
