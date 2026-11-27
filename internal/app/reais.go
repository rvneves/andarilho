package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"golang.org/x/term"

	"github.com/rvneves/andarilho/internal/baixar"
	"github.com/rvneves/andarilho/internal/config"
	"github.com/rvneves/andarilho/internal/diag"
	"github.com/rvneves/andarilho/internal/idioma"
	"github.com/rvneves/andarilho/internal/launch"
	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/proxy"
	"github.com/rvneves/andarilho/internal/rastro"
	"github.com/rvneves/andarilho/internal/sysproxy"
	"github.com/rvneves/andarilho/internal/tor"
	"github.com/rvneves/andarilho/internal/versao"
)

// Opcoes da linha de comando que mudam Deps.
type Opcoes struct {
	// SemToken abre o proxy local sem token (comparação no teste manual,
	// Ruling R8).
	SemToken bool
	// Debug liga o registro de diagnóstico em Andarilho-dados\logs;
	// ManterLog o guarda também no modo sessão.
	Debug, ManterLog bool
	// Idioma é o valor da flag --idioma ("" = não passada).
	Idioma string
}

// abrirRastro cria Andarilho-dados\logs\debug-<data>.txt. Falhar aqui só
// desliga o --debug, com aviso.
func abrirRastro(l layout.Layout, local layout.Local, t Textos) (*rastro.Rastro, string) {
	dir := filepath.Join(l.Dados, "logs")
	arq := filepath.Join(dir, "debug-"+time.Now().Format("20060102-150405")+".txt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, t.MsgRastroSemArquivo, err)
		return nil, ""
	}
	f, err := os.Create(arq)
	if err != nil {
		fmt.Fprintf(os.Stderr, t.MsgRastroSemArquivo, err)
		return nil, ""
	}
	r := rastro.Novo(f, time.Now)
	onde := "disco"
	if local == layout.LocalPendrive {
		onde = "pendrive"
	}
	r.Nota("ambiente", fmt.Sprintf("%s, %s/%s, %d CPUs, rodando de %s (%s)",
		versao.Texto(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), l.ExeDir, onde))
	return r, arq
}

// DepsReais monta Deps de verdade para o exe em exePath (caminho absoluto,
// sem links).
func DepsReais(exePath string, o Opcoes) Deps {
	l := layout.Novo(exePath)
	home, _ := os.UserHomeDir()
	local := layout.DetectarLocal(l.ExeDir, layout.TipoUnidade)
	// Idioma dos closures (rastro, download): mesma precedência de Rodar
	// (flag > config > SO), mesmas entradas → mesmo resultado.
	cfgIdioma := ""
	if c, ok, _ := config.Ler(l.Config); ok {
		cfgIdioma = c.Idioma
	}
	t := catalogo(idioma.Resolver(o.Idioma, cfgIdioma, idioma.Detectar))
	var r *rastro.Rastro
	var arqRastro string
	if o.Debug {
		r, arqRastro = abrirRastro(l, local, t)
	}
	d := Deps{
		Rastro:        r,
		ArquivoRastro: arqRastro,
		ManterRastro:  o.ManterLog,
		Idioma:        o.Idioma,
		Detectar:      idioma.Detectar,
		Layout:        l,
		Local:         local,
		Entrada:       os.Stdin,
		Saida:         os.Stdout,
		PerfilReal:    home,
		Senha:         lerSenha,
		Diagnosticar: func(ctx context.Context, perfil string, login *diag.Login) (diag.Candidato, []diag.Resultado, bool) {
			fimSys := r.Etapa("rede: ler proxy do sistema e PAC")
			cfg, _ := sysproxy.Ler() // sem leitura do registro: só os caminhos diretos
			cands := diag.CandidatosPadrao(cfg, diag.BuscarPAC(nil), login)
			cands = diag.PriorizarLembrado(cands, diag.CaminhoLembrado(perfil))
			nomes := ""
			for _, c := range cands {
				nomes += c.Nome + "; "
			}
			fimSys("candidatos: " + nomes)
			return diag.EscolherCom(ctx, cands, diag.Alvo, func(res diag.Resultado, dur time.Duration) {
				r.Nota("rede: candidato "+res.Caminho, fmt.Sprintf("[%s] parou em %s, bloqueado=%v, interceptado=%v, relógio errado=%v, inspecionada=%v, emissor=%q, pede login=%v %v, %s",
					rastro.Duracao(dur), res.Etapa, res.Bloqueado, res.Interceptado, res.RelogioErrado, res.Inspecionada, res.EmissorCert, res.PedeLogin, res.Esquemas, res.Detalhe))
			})
		},
		IniciarProxy: func(dc proxy.Discador) (*proxy.Servidor, error) {
			if o.SemToken {
				return proxy.Iniciar(dc)
			}
			return proxy.IniciarCom(dc, proxy.Opcoes{Token: proxy.NovoToken()})
		},
		Rodar: func(exe string, amb []string) (int, error) {
			return launch.Executar(exe, amb, l.Trabalho, os.Stdin, os.Stdout, os.Stderr)
		},
	}
	d.AbrirTor = func(ctx context.Context, pularDireto bool) (string, string, func(), error) {
		bins, err := tor.Extrair(tor.BinFS, filepath.Join(l.Programas, "tor"), tor.Somas())
		if err != nil {
			return "", "", nil, err
		}
		c, err := tor.Conectar(ctx, bins, filepath.Join(l.Dados, "tor-dados"), r, pularDireto)
		if err != nil {
			return "", "", nil, err
		}
		return c.SocksAddr, c.Transporte, c.Parar, nil
	}
	d.Garantir = func(ctx context.Context, dc proxy.Discador, somenteLocal bool, perguntar func(string) bool) (string, string, error) {
		return garantirReal(ctx, l, dc, perguntar, func(m string) {
			fmt.Fprintln(d.Saida, m)
			r.Nota("tela", m)
		}, r, somenteLocal, t)
	}
	return d
}

// clientePor devolve um cliente HTTP que disca pelo mesmo caminho escolhido
// no diagnóstico (sem proxy do ambiente).
func clientePor(dc proxy.Discador) *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:                 nil,
		DialContext:           dc.DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}}
}

// garantirReal prepara o Claude Code e o Git. Com uma versão local
// verificada e uma nova publicada, pergunta antes de baixar (padrão NÃO:
// abre a local na hora, Ruling R12).
func garantirReal(ctx context.Context, l layout.Layout, dc proxy.Discador, perguntar func(string) bool, diz func(string), r *rastro.Rastro, somenteLocal bool, t Textos) (string, string, error) {
	if somenteLocal {
		return garantirSoLocal(l)
	}
	cli := clientePor(dc)
	if m, _ := filepath.Glob(filepath.Join(l.Programas, "claude", "*", "claude.exe")); len(m) == 0 {
		diz(t.MsgBaixandoClaude)
	} else {
		diz(t.MsgConferindoClaude)
	}
	exe, _, errClaude := baixar.Claude{Cli: cli, Rastro: r}.Preparar(ctx, l.Programas, func(string) bool {
		if !perguntar(t.MsgPerguntaAtualizar) {
			return false
		}
		diz(t.MsgBaixandoAtualizacao)
		return true
	})
	if exe == "" {
		return "", "", errClaude
	}
	if !existe(filepath.Join(l.Programas, "git", "bin", "bash.exe")) {
		diz(t.MsgPreparandoGit)
	}
	bash, err := baixar.Gerenciador{Rastro: r}.Git(ctx, cli, l.Programas)
	if err != nil {
		return "", "", err
	}
	return exe, bash, errClaude // errClaude pode ser ErrAtualizacaoSuspeita com exe válido
}

// lerSenha lê sem eco do console. O estado do console é guardado antes e
// restaurado no fim mesmo que ReadPassword saia por erro ou pânico; o
// Ctrl+C não mata o processo no meio porque Rodar o segura
// (launch.SegurarCtrlC).
func lerSenha(prompt string) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if st, err := term.GetState(fd); err == nil {
		defer term.Restore(fd, st)
	}
	fmt.Fprint(os.Stdout, prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stdout)
	return b, err
}

// Ajuda devolve o texto do --ajuda no idioma dado, com a mensagem de segurança.
func Ajuda(i idioma.Idioma) string {
	t := catalogo(i)
	return t.MsgAjuda + t.MsgSeguranca + "\n"
}

// garantirSoLocal nao toca na rede: devolve o Claude Code e o bash ja
// presentes no pendrive, ou ErrPrecisaPreparar se faltarem. Usado no caminho
// Tor, onde downloads.claude.ai bloqueia o Tor (regra de estagio do plano 2).
func garantirSoLocal(l layout.Layout) (string, string, error) {
	m, _ := filepath.Glob(filepath.Join(l.Programas, "claude", "*", "claude.exe"))
	bash := filepath.Join(l.Programas, "git", "bin", "bash.exe")
	if len(m) == 0 || !existe(bash) {
		return "", "", ErrPrecisaPreparar
	}
	sort.Strings(m)
	return m[len(m)-1], bash, nil
}
