package baixar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rvneves/andarilho/internal/rastro"
)

// BaseClaude e a origem oficial dos releases do Claude Code.
const BaseClaude = "https://downloads.claude.ai/claude-code-releases"

// timeoutVerificar limita a consulta de /latest e do manifest quando ja ha
// uma versao local verificada: numa rede lenta, abrir logo vale mais que
// saber da atualizacao (Ruling R12). O download em si nao tem limite total,
// so o de parada (tempoParada).
const timeoutVerificar = 10 * time.Second

// ErrAtualizacaoSuspeita acompanha a versao local devolvida quando a
// atualizacao falhou por integridade/formato (nao por rede): o chamador deve
// avisar o usuario e seguir com a versao local.
var ErrAtualizacaoSuspeita = errors.New("baixar: atualizacao do Claude Code recusada por falha de integridade")

// ErrLocalCorrompido indica que nenhuma versao local passou na reconferencia.
var ErrLocalCorrompido = errors.New("baixar: claude.exe local corrompido ou sem selo de verificacao")

var errFormato = errors.New("formato inesperado")

const sufixoSelo = ".sha256"

var (
	reVersao   = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	reChecksum = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// Claude baixa o Claude Code oficial. Base vazia usa BaseClaude.
type Claude struct {
	Base string
	Cli  *http.Client
	// TimeoutVerificar substitui timeoutVerificar (testes).
	TimeoutVerificar time.Duration
	// Rastro recebe o tempo de cada etapa (--debug); nil = sem registro.
	Rastro *rastro.Rastro
}

// resultado resume um erro para o registro do --debug.
func resultado(err error) string {
	if err != nil {
		return "falhou: " + err.Error()
	}
	return "ok"
}

func (c Claude) timeoutVerificar() time.Duration {
	if c.TimeoutVerificar > 0 {
		return c.TimeoutVerificar
	}
	return timeoutVerificar
}

func (c Claude) base() string {
	if c.Base == "" {
		return BaseClaude
	}
	return strings.TrimRight(c.Base, "/")
}

func (c Claude) cli() *http.Client {
	if c.Cli == nil {
		return http.DefaultClient
	}
	return c.Cli
}

// Garantir devolve o claude.exe da versao mais recente em dir\claude\<versao>,
// baixando-a se preciso, sem perguntar (Preparar com querBaixar sempre sim).
func (c Claude) Garantir(ctx context.Context, dir string) (exe, versao string, err error) {
	return c.Preparar(ctx, dir, func(string) bool { return true })
}

// Preparar devolve um claude.exe verificado em dir\claude\<versao>. Todo exe
// devolvido e reconferido contra o selo (claude.exe.sha256) gravado apos o
// download verificado.
//
// Sem versao local, baixa a mais recente. Com versao local e uma mais nova
// publicada, chama querBaixar(nova) (nil = nao); nao = devolve a local na
// hora, sem baixar.
//
// Sem rede (falha de transporte ou parada) com versao local: a local e erro
// nil. Falha de integridade/formato com versao local: a local E um erro que
// satisfaz errors.Is(err, ErrAtualizacaoSuspeita). Sem versao local, o erro
// (com ErrLocalCorrompido se havia versoes locais e todas foram descartadas).
func (c Claude) Preparar(ctx context.Context, dir string, querBaixar func(nova string) bool) (exe, versao string, err error) {
	raiz := filepath.Join(dir, "claude")
	local, nova, corrompido, err := c.verificar(ctx, dir)
	if err == nil && nova != "" && (local == "" || (querBaixar != nil && querBaixar(nova))) {
		var exeNovo string
		if exeNovo, err = c.Baixar(ctx, dir, nova); err == nil {
			return exeNovo, nova, nil
		}
	}
	if local == "" {
		if err == nil { // nao deveria acontecer: sem local, nova vem preenchida
			err = errors.New("baixar: nenhuma versao do Claude Code disponivel")
		}
		if corrompido {
			err = errors.Join(ErrLocalCorrompido, err)
		}
		return "", "", err
	}
	exe = filepath.Join(raiz, local, "claude.exe")
	if errors.Is(err, ErrHashDiferente) || errors.Is(err, errFormato) {
		return exe, local, errors.Join(ErrAtualizacaoSuspeita, err)
	}
	podar(raiz, local)
	return exe, local, nil
}

// Verificar devolve a versao local verificada mais nova (local, "" se nao ha;
// as que nao conferem com o selo sao apagadas) e a versao publicada se for
// mais nova que ela (nova, "" se nao ha ou nao deu para saber). Com versao
// local, a consulta tem limite curto (TimeoutVerificar, 10 s); err diz por
// que nao deu para consultar.
func (c Claude) Verificar(ctx context.Context, dir string) (local, nova string, err error) {
	local, nova, _, err = c.verificar(ctx, dir)
	return local, nova, err
}

func (c Claude) verificar(ctx context.Context, dir string) (local, nova string, corrompido bool, err error) {
	raiz := filepath.Join(dir, "claude")
	loc := locais(raiz)
	for i := len(loc) - 1; i >= 0; i-- {
		fim := c.Rastro.Etapa("claude: conferir hash da versão local " + loc[i])
		if seloConfere(filepath.Join(raiz, loc[i], "claude.exe")) {
			fim("ok")
			local = loc[i]
			break
		}
		fim("não confere; apagada")
		os.RemoveAll(filepath.Join(raiz, loc[i]))
		corrompido = true
	}
	if local != "" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeoutVerificar())
		defer cancel()
	}
	fim := c.Rastro.Etapa("claude: consultar versão")
	v, _, err := c.ultima(ctx)
	if err == nil {
		fim("publicada " + v)
	} else {
		fim(resultado(err))
	}
	if err != nil {
		return local, "", corrompido, err
	}
	if local == "" || menor(local, v) {
		nova = v
	}
	return local, nova, corrompido, nil
}

// ultima le /latest e o manifest dessa versao (checksum do win32-x64).
func (c Claude) ultima(ctx context.Context) (versao, checksum string, err error) {
	corpo, err := ler(ctx, c.cli(), c.base()+"/latest")
	if err != nil {
		return "", "", fmt.Errorf("ler versao em downloads.claude.ai: %w", err)
	}
	v := strings.TrimSpace(string(corpo))
	if !reVersao.MatchString(v) {
		return "", "", fmt.Errorf("resposta inesperada de downloads.claude.ai/latest (nao e uma versao) %.40q: %w", v, errFormato)
	}
	sum, err := c.checksum(ctx, v)
	return v, sum, err
}

func (c Claude) checksum(ctx context.Context, v string) (string, error) {
	mb, err := ler(ctx, c.cli(), c.base()+"/"+v+"/manifest.json")
	if err != nil {
		return "", fmt.Errorf("ler manifest de downloads.claude.ai: %w", err)
	}
	var m struct {
		Platforms map[string]struct {
			Checksum string `json:"checksum"`
		} `json:"platforms"`
	}
	if err := json.Unmarshal(mb, &m); err != nil {
		return "", fmt.Errorf("manifest invalido de downloads.claude.ai: %w", errors.Join(errFormato, err))
	}
	sum := m.Platforms["win32-x64"].Checksum
	if !reChecksum.MatchString(sum) {
		return "", fmt.Errorf("manifest de downloads.claude.ai sem checksum valido para win32-x64: %w", errFormato)
	}
	return sum, nil
}

// Baixar baixa e verifica a versao v em dir\claude\v, grava o selo e poda
// as antigas. Sem limite de tempo total: so o de parada; um download parado
// deixa claude.exe.parcial para a proxima vez continuar (Range).
func (c Claude) Baixar(ctx context.Context, dir, v string) (string, error) {
	if !reVersao.MatchString(v) {
		return "", fmt.Errorf("versao invalida %.40q: %w", v, errFormato)
	}
	fim := c.Rastro.Etapa("claude: baixar " + v)
	exe, err := c.baixar(ctx, dir, v)
	fim(resultado(err))
	return exe, err
}

func (c Claude) baixar(ctx context.Context, dir, v string) (string, error) {
	raiz := filepath.Join(dir, "claude")
	exe := filepath.Join(raiz, v, "claude.exe")
	if _, err := os.Stat(exe); err == nil {
		if seloConfere(exe) {
			podar(raiz, v)
			return exe, nil
		}
		os.Remove(exe) // local invalido: baixa de novo
		os.Remove(exe + sufixoSelo)
	}
	sum, err := c.checksum(ctx, v)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		return "", err
	}
	if err := Arquivo(ctx, c.cli(), c.base()+"/"+v+"/win32-x64/claude.exe", exe, sum); err != nil {
		if errors.Is(err, ErrHashDiferente) {
			os.RemoveAll(filepath.Dir(exe))
		}
		return "", err // rede/parada: o .parcial fica para retomar
	}
	if err := os.WriteFile(exe+sufixoSelo, []byte(strings.ToLower(sum)), 0o644); err != nil {
		os.RemoveAll(filepath.Dir(exe))
		return "", err
	}
	podar(raiz, v)
	return exe, nil
}

// seloConfere reconfere o exe contra o arquivo exe+".sha256".
func seloConfere(exe string) bool {
	esperado, err := os.ReadFile(exe + sufixoSelo)
	if err != nil {
		return false
	}
	f, err := os.Open(exe)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), strings.TrimSpace(string(esperado)))
}

// locais lista versoes com claude.exe, da mais antiga para a mais nova.
func locais(raiz string) []string {
	ents, _ := os.ReadDir(raiz)
	var vs []string
	for _, e := range ents {
		if !e.IsDir() || !reVersao.MatchString(e.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(raiz, e.Name(), "claude.exe")); err == nil {
			vs = append(vs, e.Name())
		}
	}
	sort.Slice(vs, func(i, j int) bool { return menor(vs[i], vs[j]) })
	return vs
}

func menor(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range pa {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return false
}

// podar mantem so a versao atual e a anterior.
func podar(raiz, atual string) {
	var outras []string
	for _, v := range locais(raiz) {
		if v != atual {
			outras = append(outras, v)
		}
	}
	// outras esta em ordem crescente; fica so a mais nova delas.
	for i := 0; i < len(outras)-1; i++ {
		os.RemoveAll(filepath.Join(raiz, outras[i]))
	}
}
