// Package tor sobe o Tor embutido e o oferece como caminho SOCKS5 ao proxy
// local, para o tráfego de execução passar por uma rede que bloqueia o Claude.
package tor

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Config descreve uma tentativa de conexão do Tor. Transporte ∈ "direto",
// "obfs4", "snowflake". Pontes são as linhas Bridge quando há transporte.
type Config struct {
	Transporte     string
	Pontes         []string
	DataDir, GeoIP string
}

// Torrc gera o texto do torrc para c. lyrebird e snowflake são os caminhos
// dos executáveis de transporte (usados conforme o Transporte).
func Torrc(c Config, lyrebird, snowflake string) string {
	var b strings.Builder
	// SocksPort auto: o Tor escolhe uma porta livre e a informa no log
	// ("Opened Socks listener ... on 127.0.0.1:NNNN"). Evita o TOCTOU de
	// escolher a porta aqui e o Tor nao conseguir abri-la.
	b.WriteString("SocksPort auto\n")
	fmt.Fprintf(&b, "DataDirectory %s\n", c.DataDir)
	fmt.Fprintf(&b, "GeoIPFile %s\n", c.GeoIP)
	b.WriteString("Log notice stdout\n")
	switch c.Transporte {
	case "obfs4":
		fmt.Fprintf(&b, "ClientTransportPlugin obfs4 exec %s\n", lyrebird)
	case "snowflake":
		fmt.Fprintf(&b, "ClientTransportPlugin snowflake exec %s\n", snowflake)
	}
	if c.Transporte != "direto" && len(c.Pontes) > 0 {
		b.WriteString("UseBridges 1\n")
		for _, p := range c.Pontes {
			fmt.Fprintf(&b, "Bridge %s\n", p)
		}
	}
	return b.String()
}

var reBootstrap = regexp.MustCompile(`Bootstrapped (\d+)%`)
var reListener = regexp.MustCompile(`Opened Socks listener.*on (127\.0\.0\.1:\d+)`)

// PortaDoListener extrai o endereço 127.0.0.1:porta da linha em que o Tor
// anuncia o SocksPort aberto; "" se a linha não é essa.
func PortaDoListener(linha string) string {
	if m := reListener.FindStringSubmatch(linha); m != nil {
		return m[1]
	}
	return ""
}

// EstadoBootstrap lê uma linha de log do Tor. pct é a porcentagem de
// "Bootstrapped NN%", ou -1 se a linha não fala de bootstrap. erro=true em
// linhas [err].
func EstadoBootstrap(linha string) (pct int, erro bool) {
	if strings.Contains(linha, "[err]") {
		return -1, true
	}
	if m := reBootstrap.FindStringSubmatch(linha); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n, false
	}
	return -1, false
}
