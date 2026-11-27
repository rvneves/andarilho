package tor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/rvneves/andarilho/internal/launch"
	"github.com/rvneves/andarilho/internal/rastro"
)

// ErrNaoConectou: nenhum degrau da escada (direto, obfs4, snowflake) chegou a
// bootstrapar 100%.
var ErrNaoConectou = errors.New("tor: não consegui passar por esta rede nem pelo Tor")

// Conexao é um Tor pronto: SocksAddr é o 127.0.0.1:porta do SOCKS5, e Parar
// encerra o processo (e os transportes) via Job Object.
type Conexao struct {
	SocksAddr  string
	Transporte string
	parar      func()
}

// Parar encerra o Tor desta conexão.
func (c *Conexao) Parar() {
	if c != nil && c.parar != nil {
		c.parar()
	}
}

type degrau struct {
	nome    string
	pontes  []string
	timeout time.Duration
}

// Conectar tenta direto → obfs4 → snowflake, cada um com seu timeout, e
// devolve o primeiro que bootstrapar. Registra cada tentativa no rastro.
func Conectar(ctx context.Context, bins Bins, dir string, r *rastro.Rastro, pularDireto bool) (*Conexao, error) {
	degraus := []degrau{
		{"direto", nil, 60 * time.Second},
		{"obfs4", pontesObfs4(), 90 * time.Second},
		{"snowflake", pontesSnowflake(), 120 * time.Second},
	}
	// Numa rede que inspeciona/bloqueia o TLS, o Tor direto cai em "bad CERTS
	// cell" e só desperdiça o timeout: começa direto no obfs4.
	if pularDireto {
		r.Nota("tor", "degrau direto pulado (rede inspeciona/bloqueia o TLS)")
		degraus = degraus[1:]
	}
	for _, d := range degraus {
		if ctx.Err() != nil {
			break
		}
		fim := r.Etapa("tor: " + d.nome)
		cctx, cancel := context.WithTimeout(ctx, d.timeout)
		cfg := Config{
			Transporte: d.nome,
			Pontes:     d.pontes,
			DataDir:    filepath.Join(dir, d.nome),
			GeoIP:      bins.GeoIP,
		}
		c, err := subir(cctx, cfg, bins, r)
		cancel()
		if err == nil {
			fim("conectado em " + c.SocksAddr)
			return c, nil
		}
		fim(err.Error())
	}
	return nil, ErrNaoConectou
}

// subir escreve o torrc, sobe o tor.exe no Job Object e lê o stdout até
// Bootstrapped 100% (sucesso) ou erro/EOF/timeout.
func subir(ctx context.Context, cfg Config, bins Bins, r *rastro.Rastro) (*Conexao, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	torrcPath := filepath.Join(cfg.DataDir, "torrc")
	if err := os.WriteFile(torrcPath, []byte(Torrc(cfg, bins.Lyrebird, bins.Lyrebird)), 0o600); err != nil {
		return nil, err
	}
	// O processo NÃO é atado ao ctx do degrau: ctx limita só a espera do
	// bootstrap. Depois de conectar, o tor vive até Parar() — senão o cancel
	// do degrau (ou seu timeout) mataria o Tor no meio da sessão.
	cmd := exec.Command(bins.Tor, "-f", torrcPath)
	saida, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	fechar, err := launch.IniciarNoJob(cmd)
	if err != nil {
		return nil, err
	}
	parar := func() {
		fechar()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		cmd.Wait()
	}

	// Uma goroutine lê o log, guarda o endereço do SocksPort que o Tor abriu
	// e manda o desfecho: sucesso só quando bootstrapou 100% E a porta SOCKS
	// foi anunciada. [err] ou EOF antes disso = falha.
	type desfecho struct {
		socks string
		err   error
	}
	res := make(chan desfecho, 1)
	go func() {
		sc := bufio.NewScanner(saida)
		socks := ""
		for sc.Scan() {
			linha := sc.Text()
			// registra no --debug as linhas que explicam falhas (listener,
			// avisos e erros do Tor); nao sao segredo.
			if (PortaDoListener(linha) != "" || strings.Contains(linha, "[warn]") || strings.Contains(linha, "[err]")) && !strings.Contains(linha, "GeoIPv6File") {
				r.Nota("tor "+cfg.Transporte, linha)
			}
			if p := PortaDoListener(linha); p != "" {
				socks = p
			}
			if pct, erro := EstadoBootstrap(linha); erro {
				res <- desfecho{err: fmt.Errorf("tor %s: %s", cfg.Transporte, linha)}
				return
			} else if pct == 100 && socks != "" {
				res <- desfecho{socks: socks}
				return
			}
		}
		res <- desfecho{err: fmt.Errorf("tor %s: bootstrap sem SocksPort aberto", cfg.Transporte)}
	}()

	select {
	case d := <-res:
		if d.err != nil {
			parar()
			return nil, d.err
		}
		// Confirma que a porta SOCKS realmente aceita conexão antes de
		// declarar sucesso (o bootstrap 100% nao garante o listener local).
		if err := confirmarSocks(d.socks); err != nil {
			parar()
			return nil, fmt.Errorf("tor %s: SocksPort %s nao responde: %w", cfg.Transporte, d.socks, err)
		}
		go io.Copy(io.Discard, saida) // não deixa o tor travar escrevendo no stdout
		return &Conexao{
			SocksAddr:  d.socks,
			Transporte: cfg.Transporte,
			parar:      parar,
		}, nil
	case <-ctx.Done():
		parar() // timeout do degrau: mata o tor e falha
		return nil, fmt.Errorf("tor %s: %w", cfg.Transporte, ctx.Err())
	}
}

// confirmarSocks abre e fecha uma conexão TCP ao SocksPort do Tor, só para
// garantir que o listener local está de pé.
func confirmarSocks(addr string) error {
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}
	c.Close()
	return nil
}
