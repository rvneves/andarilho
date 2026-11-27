// Package diag testa a conexao com a API por varios caminhos de rede,
// explica as falhas em portugues simples e escolhe o primeiro que funciona.
//
// Nunca desliga a verificacao de certificado: um certificado invalido e
// tratado como interceptacao e o caminho e descartado.
package diag

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rvneves/andarilho/internal/doh"
	"github.com/rvneves/andarilho/internal/proxy"
	"github.com/rvneves/andarilho/internal/sysproxy"
)

// Alvo padrao dos testes de conexao.
const Alvo = "api.anthropic.com"

// Etapa em que o teste parou (EtapaOK = funcionou).
type Etapa string

const (
	EtapaDNS       Etapa = "dns"
	EtapaTCP       Etapa = "tcp"
	EtapaTLS       Etapa = "tls"
	EtapaHTTP      Etapa = "http"
	EtapaOK        Etapa = "ok"
	EtapaBloqueado Etapa = "bloqueado"
)

// Resultado de um teste. Detalhe e o erro tecnico (para log); Frase e o que
// se mostra ao usuario. Esquemas lista o Proxy-Authenticate quando PedeLogin.
type Resultado struct {
	Caminho      string
	Alvo         string
	Etapa        Etapa
	Interceptado bool
	// RelogioErrado: certificado fora da validade pelo relogio local (etapa
	// TLS); numa maquina publica o mais provavel e data/hora erradas.
	RelogioErrado bool
	PedeLogin     bool
	// Bloqueado: o TLS fechou mas a resposta nao veio da Anthropic (pagina
	// de bloqueio do firewall).
	Bloqueado bool
	// Inspecionada: o certificado passa pela loja do sistema, mas nao pelas
	// raizes publicas embutidas — a rede abre o HTTPS com uma raiz injetada.
	Inspecionada bool
	EmissorCert  string
	Esquemas     []string
	Detalhe      string
}

// Frase explica o resultado em uma frase curta, sem detalhes tecnicos nem
// credenciais.
func (r Resultado) Frase() string {
	alvo := r.Alvo
	if alvo == "" {
		alvo = Alvo
	}
	switch {
	case r.PedeLogin:
		if len(r.Esquemas) > 0 && !temBasic(r.Esquemas) {
			return "O proxy da rede pede usuário e senha, num formato que o Andarilho não suporta (" +
				strings.Join(r.Esquemas, ", ") + ")."
		}
		return "O proxy da rede pede usuário e senha."
	case r.Etapa == EtapaOK:
		if r.Inspecionada {
			return "A conexão com " + alvo + " funciona, mas atenção: esta rede abre as conexões seguras; quem controla a rede pode ver o conteúdo das suas conversas."
		}
		return "A conexão com " + alvo + " funciona."
	case r.Etapa == EtapaDNS:
		return "O nome " + alvo + " não resolve nesta rede."
	case r.Etapa == EtapaTCP:
		return "A rede bloqueia ou não completa a conexão com " + alvo + "."
	case r.Etapa == EtapaTLS && r.RelogioErrado:
		return "A data ou a hora deste computador parece errada; o certificado do site não confere com ela. Corrija o relógio do Windows e tente de novo."
	case r.Etapa == EtapaTLS && r.Interceptado:
		return "A conexão está sendo interceptada (certificado inválido)."
	case r.Etapa == EtapaTLS:
		return "A conexão segura com " + alvo + " falhou."
	case r.Etapa == EtapaBloqueado:
		return "Esta rede bloqueia o acesso ao Claude."
	case r.Etapa == EtapaHTTP:
		return alvo + " não respondeu como esperado."
	}
	return "Não foi possível testar a conexão com " + alvo + "."
}

func temBasic(esq []string) bool {
	for _, e := range esq {
		if strings.EqualFold(e, "Basic") {
			return true
		}
	}
	return false
}

// Candidato e um caminho de rede a testar.
type Candidato struct {
	Nome     string
	Discador proxy.Discador
}

// Login para o proxy do sistema (opcional).
type Login struct {
	Usuario, Senha string
}

const (
	timeoutTeste = 15 * time.Second // teto de um teste inteiro (dial+TLS+GET)
	timeoutPAC   = 5 * time.Second
	maxPAC       = 1 << 20
	arquivoRede  = "andarilho-rede.json"
)

// testador permite injetar raizes nos testes; nil = raizes do sistema.
type testador struct {
	raizes         *x509.CertPool
	raizesPublicas *x509.CertPool
	agora          func() time.Time // nil = relogio do sistema
}

// Testar conecta em alvo:443 pelo discador, faz TLS com verificacao normal
// e manda GET /; qualquer status HTTP conta como sucesso.
func Testar(ctx context.Context, d proxy.Discador, alvo string) Resultado {
	return novoTestador().testar(ctx, d, alvo)
}

func (t testador) testar(ctx context.Context, d proxy.Discador, alvo string) Resultado {
	r := Resultado{Alvo: alvo}
	ctx, cancel := context.WithTimeout(ctx, timeoutTeste)
	defer cancel()

	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(alvo, "443"))
	if err != nil {
		r.Detalhe = err.Error()
		var pl *proxy.ErroPedeLogin
		switch {
		case errors.Is(err, proxy.ErrProxyPedeLogin):
			r.Etapa, r.PedeLogin = EtapaTCP, true
			if errors.As(err, &pl) {
				r.Esquemas = append([]string(nil), pl.Esquemas...)
			}
		case falhaDNS(err, alvo):
			r.Etapa = EtapaDNS
		default:
			// recusa, timeout ou erro generico do proxy de cima
			r.Etapa = EtapaTCP
		}
		return r
	}
	defer conn.Close()
	if prazo, ok := ctx.Deadline(); ok {
		conn.SetDeadline(prazo)
	}

	tc := tls.Client(conn, &tls.Config{
		ServerName: alvo,
		RootCAs:    t.raizes,
		MinVersion: tls.VersionTLS12,
		Time:       t.agora,
	})
	if err := tc.HandshakeContext(ctx); err != nil {
		r.Etapa, r.Detalhe = EtapaTLS, err.Error()
		if foraDaValidade(err) {
			// o Go acusa a validade antes da cadeia: confirma se o
			// certificado e legitimo antes de culpar o relogio
			r.RelogioErrado = t.certLegitimoForaDeHora(ctx, d, alvo)
			r.Interceptado = !r.RelogioErrado
		} else {
			r.Interceptado = certInvalido(err)
		}
		return r
	}

	t.classificarCert(&r, tc.ConnectionState(), alvo)

	req := "GET / HTTP/1.1\r\nHost: " + alvo + "\r\nUser-Agent: andarilho-diag\r\nConnection: close\r\n\r\n"
	if _, err := io.WriteString(tc, req); err != nil {
		r.Etapa, r.Detalhe = EtapaHTTP, err.Error()
		return r
	}
	resp, err := http.ReadResponse(bufio.NewReader(tc), nil)
	if err != nil {
		r.Etapa, r.Detalhe = EtapaHTTP, err.Error()
		return r
	}
	resp.Body.Close()
	if respostaGenuina(resp) {
		r.Etapa, r.Detalhe = EtapaOK, resp.Status
	} else {
		r.Etapa, r.Bloqueado, r.Detalhe = EtapaBloqueado, true, resp.Status
	}
	return r
}

// respostaGenuina diz se a resposta veio da borda da Anthropic (Cloudflare,
// que sempre manda CF-RAY) e nao de uma pagina de bloqueio do firewall.
func respostaGenuina(resp *http.Response) bool {
	return resp.Header.Get("CF-RAY") != ""
}

// falhaDNS: o nome do alvo nao resolveu. Um DNSError de outro nome (ex.: o
// do proxy de cima) nao conta: ai o problema e chegar no proxy.
func falhaDNS(err error, alvo string) bool {
	var de *net.DNSError
	if errors.As(err, &de) {
		return de.Name == "" || strings.EqualFold(strings.TrimSuffix(de.Name, "."), alvo)
	}
	msg := err.Error()
	return strings.Contains(msg, "doh: resolver") || strings.Contains(msg, "no such host")
}

// foraDaValidade: certificado expirado ou ainda nao valido pelo relogio
// local. Nao e tratado como interceptacao: em maquina publica o relogio
// errado e a causa mais comum.
func foraDaValidade(err error) bool {
	var ci x509.CertificateInvalidError
	return errors.As(err, &ci) && ci.Reason == x509.Expired
}

// errSondaFim aborta o handshake da sonda depois de classificar.
var errSondaFim = errors.New("diag: sonda encerrada")

// certLegitimoForaDeHora abre uma conexao nova so para classificar o
// certificado: verifica a cadeia apresentada (mesmas raizes do teste real)
// num instante dentro da validade do certificado. true = cadeia e nome
// conferem, so o relogio local esta errado. Qualquer outro desfecho = false
// (pende para o aviso de interceptacao).
func (t testador) certLegitimoForaDeHora(ctx context.Context, d proxy.Discador, alvo string) bool {
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(alvo, "443"))
	if err != nil {
		return false
	}
	defer conn.Close()
	if prazo, ok := ctx.Deadline(); ok {
		conn.SetDeadline(prazo)
	}
	legitimo := false
	// ATENCAO: InsecureSkipVerify aqui serve SO para classificar. A
	// verificacao e feita a mao em VerifyPeerCertificate, que sempre devolve
	// errSondaFim: o handshake e abortado, nenhum dado de aplicacao e enviado
	// e a conexao e descartada. Trafego de verdade nunca usa esta config.
	cfg := &tls.Config{
		ServerName:         alvo,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(brutos [][]byte, _ [][]*x509.Certificate) error {
			legitimo = cadeiaConfere(brutos, alvo, t.raizes)
			return errSondaFim
		},
	}
	tls.Client(conn, cfg).HandshakeContext(ctx)
	return legitimo
}

// cadeiaConfere verifica a cadeia no meio da validade do certificado folha.
func cadeiaConfere(brutos [][]byte, alvo string, raizes *x509.CertPool) bool {
	if len(brutos) == 0 {
		return false
	}
	var certs []*x509.Certificate
	for _, b := range brutos {
		c, err := x509.ParseCertificate(b)
		if err != nil {
			return false
		}
		certs = append(certs, c)
	}
	folha := certs[0]
	inter := x509.NewCertPool()
	for _, c := range certs[1:] {
		inter.AddCert(c)
	}
	meio := folha.NotBefore.Add(folha.NotAfter.Sub(folha.NotBefore) / 2)
	_, err := folha.Verify(x509.VerifyOptions{
		DNSName:       alvo,
		Roots:         raizes,
		Intermediates: inter,
		CurrentTime:   meio,
	})
	return err == nil
}

func certInvalido(err error) bool {
	var ua x509.UnknownAuthorityError
	var he x509.HostnameError
	var ci x509.CertificateInvalidError
	return errors.As(err, &ua) || errors.As(err, &he) || errors.As(err, &ci)
}

// Escolher testa os candidatos em sequencia (nao em paralelo, para nao
// martelar uma rede hostil) e para no primeiro EtapaOK. Devolve tambem os
// resultados de todos os testados, na ordem. Um resultado com PedeLogin pode
// estar entre eles mesmo quando outro caminho funcionou: quem chama deve
// percorrer a lista para oferecer o login.
func Escolher(ctx context.Context, cands []Candidato, alvo string) (Candidato, []Resultado, bool) {
	return novoTestador().escolher(ctx, cands, alvo)
}

// EscolherCom faz o mesmo que Escolher e chama aoTestar (se não for nil)
// depois de cada candidato, com o resultado e quanto o teste levou (--debug).
func EscolherCom(ctx context.Context, cands []Candidato, alvo string, aoTestar func(Resultado, time.Duration)) (Candidato, []Resultado, bool) {
	return novoTestador().escolherCom(ctx, cands, alvo, aoTestar)
}

func (t testador) escolher(ctx context.Context, cands []Candidato, alvo string) (Candidato, []Resultado, bool) {
	return t.escolherCom(ctx, cands, alvo, nil)
}

func (t testador) escolherCom(ctx context.Context, cands []Candidato, alvo string, aoTestar func(Resultado, time.Duration)) (Candidato, []Resultado, bool) {
	var res []Resultado
	for _, c := range cands {
		if ctx.Err() != nil {
			break
		}
		ini := time.Now()
		r := t.testar(ctx, c.Discador, alvo)
		r.Caminho = c.Nome
		if aoTestar != nil {
			aoTestar(r, time.Since(ini))
		}
		res = append(res, r)
		if r.Etapa == EtapaOK {
			return c, res, true
		}
	}
	return Candidato{}, res, false
}

// CandidatosPadrao monta, em ordem: "direto", "proxy do sistema" (so quando
// o sistema indica um proxy para a API) e "DNS público".
//
// "proxy do sistema + DNS público" do plano foi descartado: o ProxyAcima
// manda o nome no CONNECT e quem resolve e o proxy, entao o DNS local nao
// entra e o candidato seria identico a "proxy do sistema".
func CandidatosPadrao(cfgSistema sysproxy.Config, buscarPAC func(string) (string, error), login *Login) []Candidato {
	cands := []Candidato{{Nome: "direto", Discador: proxy.Direto{}}}
	if srv, err := sysproxy.ServidorPara(cfgSistema, "https://"+Alvo+"/", buscarPAC); err == nil && srv != "" {
		pa := proxy.ProxyAcima{Endereco: srv}
		if login != nil {
			pa.Usuario, pa.Senha = login.Usuario, login.Senha
		}
		cands = append(cands, Candidato{Nome: "proxy do sistema", Discador: pa})
	}
	cands = append(cands, Candidato{Nome: "DNS público", Discador: proxy.Direto{Resolver: doh.Resolvedor{}.DialContext}})
	return cands
}

// PriorizarLembrado devolve uma copia de cands com o candidato de nome
// lembrado na frente; nome vazio ou desconhecido mantem a ordem.
func PriorizarLembrado(cands []Candidato, lembrado string) []Candidato {
	out := make([]Candidato, 0, len(cands))
	for _, c := range cands {
		if lembrado != "" && c.Nome == lembrado {
			out = append(out, c)
		}
	}
	for _, c := range cands {
		if lembrado == "" || c.Nome != lembrado {
			out = append(out, c)
		}
	}
	return out
}

// BuscarPAC devolve a funcao que baixa o script PAC (teto de 5s e 1 MiB).
// cli nil usa um cliente sem proxy.
func BuscarPAC(cli *http.Client) func(string) (string, error) {
	if cli == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = nil
		cli = &http.Client{Transport: tr}
	}
	return func(u string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeoutPAC)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return "", err
		}
		resp, err := cli.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("PAC: HTTP %d", resp.StatusCode)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxPAC+1))
		if err != nil {
			return "", err
		}
		if len(b) > maxPAC {
			return "", errors.New("PAC: script grande demais")
		}
		return string(b), nil
	}
}

type rede struct {
	Caminho string `json:"caminho"`
}

// LembrarCaminho grava o nome do caminho escolhido em
// perfilDir\andarilho-rede.json (escrita atomica).
func LembrarCaminho(perfilDir, nome string) error {
	b, err := json.Marshal(rede{Caminho: nome})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(perfilDir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(perfilDir, arquivoRede+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if errFechar := f.Close(); err == nil {
		err = errFechar
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(perfilDir, arquivoRede))
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// CaminhoLembrado le o caminho gravado; arquivo ausente ou corrompido = "".
func CaminhoLembrado(perfilDir string) string {
	b, err := os.ReadFile(filepath.Join(perfilDir, arquivoRede))
	if err != nil {
		return ""
	}
	var r rede
	if json.Unmarshal(b, &r) != nil {
		return ""
	}
	return r.Caminho
}

// novoTestador monta o testador de producao: raizes do sistema (nil) para o
// handshake e raizes publicas embutidas para detectar inspecao.
func novoTestador() testador { return testador{raizesPublicas: RaizesPublicas()} }

// classificarCert, apos um handshake OK, anota o emissor do certificado e,
// quando ha raizes publicas, marca Inspecionada se a cadeia so confere pela
// loja do sistema (raiz injetada pela rede), nao pelas publicas.
func (t testador) classificarCert(r *Resultado, cs tls.ConnectionState, alvo string) {
	if len(cs.PeerCertificates) == 0 {
		return
	}
	folha := cs.PeerCertificates[0]
	r.EmissorCert = folha.Issuer.CommonName
	if r.EmissorCert == "" && len(folha.Issuer.Organization) > 0 {
		r.EmissorCert = folha.Issuer.Organization[0]
	}
	if t.raizesPublicas == nil {
		return
	}
	var brutos [][]byte
	for _, c := range cs.PeerCertificates {
		brutos = append(brutos, c.Raw)
	}
	r.Inspecionada = !cadeiaConfere(brutos, alvo, t.raizesPublicas)
}
