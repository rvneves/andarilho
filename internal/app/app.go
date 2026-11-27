// Package app liga as peças do Andarilho: trava, preferências, cofre,
// diagnóstico de rede, download e execução do Claude Code.
package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rvneves/andarilho/internal/baixar"
	"github.com/rvneves/andarilho/internal/cofre"
	"github.com/rvneves/andarilho/internal/config"
	"github.com/rvneves/andarilho/internal/diag"
	"github.com/rvneves/andarilho/internal/idioma"
	"github.com/rvneves/andarilho/internal/launch"
	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/proxy"
	"github.com/rvneves/andarilho/internal/rastro"
)

// ErrPrecisaPreparar: sobre Tor, faltam o Claude Code ou o Git locais; o
// usuario precisa preparar o pendrive numa rede sem bloqueio.
var ErrPrecisaPreparar = errors.New("app: prepare o pendrive numa rede sem bloqueio")

// Códigos de saída de Rodar.
const (
	SaidaOK         = 0
	SaidaErro       = 1
	SaidaSemRede    = 2
	SaidaJaAberto   = 3
	tentativasSenha = 3
)

// Deps reúne tudo o que Rodar usa do mundo externo, para os testes
// trocarem por falsos. DepsReais monta a versão de verdade.
type Deps struct {
	Layout  layout.Layout
	Local   layout.Local
	Entrada io.Reader
	Saida   io.Writer
	// PerfilReal é o %USERPROFILE% real (os.UserHomeDir), só para o aviso
	// de pasta de trabalho dentro do perfil do dono da máquina.
	PerfilReal string
	// Senha lê uma senha sem eco.
	Senha func(prompt string) ([]byte, error)
	// Diagnosticar testa os caminhos de rede; login (nil = sem) vai para o
	// candidato "proxy do sistema".
	Diagnosticar func(ctx context.Context, perfil string, login *diag.Login) (diag.Candidato, []diag.Resultado, bool)
	// Garantir deixa o Claude Code e o Git portátil prontos, baixando pelo
	// discador escolhido no diagnóstico. perguntar faz uma pergunta [s/N]
	// ao usuário (true = sim), para a atualização do Claude Code (R12).
	Garantir func(ctx context.Context, d proxy.Discador, somenteLocal bool, perguntar func(prompt string) bool) (claudeExe, bash string, err error)
	// AbrirTor sobe o Tor embutido e devolve o endereço SOCKS5, o transporte
	// que funcionou e um encerrador. nil = sem Tor (plano 1).
	AbrirTor func(ctx context.Context, pularDireto bool) (socksAddr, transporte string, parar func(), err error)
	// IniciarProxy abre o proxy local (com ou sem token).
	IniciarProxy func(proxy.Discador) (*proxy.Servidor, error)
	// Rodar executa o Claude Code e espera ele terminar.
	Rodar func(exe string, amb []string) (int, error)
	// Fechar guarda o perfil no cofre; nil = cofre.Fechar (os testes trocam
	// para simular limpeza incompleta).
	Fechar func(pasta, arquivo string, senha []byte) error
	// Rastro é o registro do --debug (nil = desligado). ArquivoRastro é o
	// arquivo onde ele grava, para dizer onde ficou ou apagá-lo no modo
	// sessão (a menos que ManterRastro, o --manter-log).
	Rastro        *rastro.Rastro
	ArquivoRastro string
	ManterRastro  bool
	// Idioma é o valor da flag --idioma ("" = não passada). Detectar lê o
	// idioma do SO (nil = usa idioma.Detectar). A precedência é
	// flag > config > SO (idioma.Resolver).
	Idioma   string
	Detectar func() idioma.Idioma
}

// sessao guarda o estado de uma execução de Rodar.
type sessao struct {
	ctx          context.Context
	d            Deps
	l            layout.Layout
	t            Textos
	in           *bufio.Reader
	cfg          config.Config
	senha        []byte // senha do cofre; zerada depois do Fechar
	somenteLocal bool   // caminho Tor: nao baixa binarios (regra de estagio)
	pararTor     func() // encerra o Tor na saida (nil = nao abriu)
	redeInsegura bool   // rede inspeciona HTTPS ou saida via Tor: login novo fica exposto
	motivoFim    string // motivo do fim, para o --debug (vazio = normal)

	idiomaResolvido idioma.Idioma // idioma em uso; gravado no config (Task 6)
}

// diz escreve uma frase já pronta (sem formatação). dizf é a variante com
// verbos; separadas para o go vet não acusar "format string não-constante"
// nas frases que agora vêm da struct Textos.
func (s *sessao) diz(msg string) {
	fmt.Fprintln(s.d.Saida, msg)
	s.d.Rastro.Nota("tela", msg)
}

func (s *sessao) dizf(formato string, a ...any) {
	s.diz(fmt.Sprintf(formato, a...))
}

// etapa mede uma etapa no registro do --debug.
func (s *sessao) etapa(nome string) func(string) { return s.d.Rastro.Etapa(nome) }

// fim resume o ok de uma etapa para o registro do --debug.
func fim(ok bool) string {
	if ok {
		return "ok"
	}
	return "parou"
}

// sim faz uma pergunta [s/N]: só "s" ou "sim" é sim; Enter, outra resposta
// ou fim da entrada é não.
func (s *sessao) sim(prompt string) bool {
	resp, _ := s.pergunta(prompt)
	return strings.EqualFold(resp, "s") || strings.EqualFold(resp, "sim")
}

func (s *sessao) pergunta(prompt string) (string, bool) {
	fmt.Fprint(s.d.Saida, prompt)
	// só o tempo de espera vai para o registro, nunca a resposta (pode ser
	// o usuário do proxy)
	defer s.etapa("pergunta: " + strings.TrimRight(strings.TrimSpace(prompt), ":"))("respondida")
	linha, err := s.in.ReadString('\n')
	if err != nil && linha == "" {
		fmt.Fprintln(s.d.Saida)
		return "", false
	}
	return strings.TrimSpace(linha), true
}

// Rodar executa o fluxo inteiro e devolve o código de saída.
func Rodar(ctx context.Context, d Deps) (codigo int) {
	s := &sessao{ctx: ctx, d: d, l: d.Layout, in: bufio.NewReader(d.Entrada)}
	// Idioma resolvido antes de qualquer mensagem: flag > config > SO. A config
	// é lida de novo em lerConfig (leitura barata, idempotente).
	detectar := d.Detectar
	if detectar == nil {
		detectar = idioma.Detectar
	}
	cfgIdioma := ""
	if c, ok, _ := config.Ler(s.l.Config); ok {
		cfgIdioma = c.Idioma
	}
	s.idiomaResolvido = idioma.Resolver(d.Idioma, cfgIdioma, detectar)
	s.t = catalogo(s.idiomaResolvido)
	defer func() {
		if s.pararTor != nil {
			s.pararTor()
		}
	}()
	defer s.fecharRastro()            // o último a rodar: registra até o encerrar
	defer func() { clear(s.senha) }() // closure: s.senha muda depois

	// O Ctrl+C não pode matar o Andarilho com o perfil aberto (no meio de
	// Abrir/Fechar ou com o Claude Code rodando): segura durante tudo.
	defer launch.SegurarCtrlC()()

	// 1. Instância única.
	fimTrava := s.etapa("inicio: trava")
	liberar, err := config.Travar(s.l.Trava)
	fimTrava(resultadoErro(err))
	if errors.Is(err, config.ErrJaAberto) {
		s.diz(s.t.MsgJaAberto)
		return SaidaJaAberto
	}
	if err != nil {
		s.dizf(s.t.MsgErroTrava, err)
		return SaidaErro
	}
	defer liberar()

	// Rodando de dentro do perfil real (ex.: Downloads), o Claude Code lê
	// CLAUDE.md/.mcp.json/agentes das pastas acima: pergunta, padrão NÃO
	// (Rulings R4 e R11).
	if launch.DentroDoPerfilReal(s.l.ExeDir, d.PerfilReal) {
		s.diz(s.t.MsgDentroDoPerfil)
		if !s.sim(s.t.PromptContinuar) {
			s.diz(s.t.MsgMoverParaRaiz)
			s.motivoFim = "usuário recusou rodar da pasta de usuário"
			return SaidaErro
		}
	}

	// Restos de Abrir/Fechar interrompidos ficam fora da pasta do perfil e
	// nunca são selados; apaga antes de olhar se o perfil ficou aberto.
	fimRestos := s.etapa("inicio: restos de sessão interrompida")
	if err := cofre.Recuperar(s.l.Perfil); err != nil {
		s.dizf(s.t.MsgErroRestos, err)
	}
	fimRestos("ok")

	fimConfig := s.etapa("inicio: preferências")
	primeiraVez, err := s.lerConfig()
	fimConfig(fmt.Sprintf("primeira vez=%v protegido=%v modo sessão=%v", primeiraVez, s.cfg.Protegido, s.cfg.ModoSessao))
	if err != nil {
		s.dizf(s.t.MsgErroGravarConfig, err)
		return SaidaErro
	}

	// 2. Sessão anterior que caiu.
	fimAnterior := s.etapa("inicio: sessão anterior")
	cod, ok := s.recuperarSessaoAnterior()
	fimAnterior(fim(ok))
	if !ok {
		return cod
	}

	// 3. Primeira execução. Sem config e sem cofre (lerConfig garante que
	// não há cofre), o que houver em perfil/home/temp não é de quem está
	// aqui agora: apaga antes de perguntar, para nunca reaproveitar o login
	// de outra pessoa.
	if primeiraVez {
		fimPrimeira := s.etapa("primeira vez")
		if err := s.apagarSessao(); err != nil {
			s.dizf(s.t.MsgErroLimpar, err)
		}
		cod, ok := s.primeiraVez()
		fimPrimeira(fim(ok))
		if !ok {
			return cod
		}
	}

	if err := s.l.Criar(); err != nil {
		s.dizf(s.t.MsgErroPastas, err)
		return SaidaErro
	}

	// 4. Abrir o cofre. A partir daqui, sair sempre guarda/limpa (passo 7).
	fimCofre := s.etapa("cofre: abrir")
	cod, ok = s.abrirCofre()
	fimCofre(fim(ok))
	if !ok {
		return cod
	}
	defer func() {
		fimEnc := s.etapa("encerrar")
		ok := s.encerrar()
		fimEnc(fim(ok))
		if !ok && codigo == SaidaOK {
			codigo = SaidaErro
		}
	}()

	// 5. Diagnóstico.
	fimRede := s.etapa("rede: diagnóstico")
	cand, cod, ok := s.escolherCaminho()
	if !ok {
		fimRede("sem caminho")
		return cod
	}
	fimRede("caminho " + cand.Nome)

	// 6. Claude Code + Git, proxy local, execução.
	return s.abrirClaude(cand)
}

// lerConfig lê config.json. true = primeira execução. Se perfil.cofre
// existe, o modo é Protegido seja o que for que a config diga (Ruling R5):
// nunca se cria cofre novo nem se apaga o perfil por cima dele. Config
// ilegível é guardada como config.json.ilegivel, não descartada.
func (s *sessao) lerConfig() (bool, error) {
	cfg, temConfig, err := config.Ler(s.l.Config)
	if err != nil {
		destino := s.l.Config + ".ilegivel-" + time.Now().Format("20060102-150405")
		os.Remove(destino)
		if rerr := os.Rename(s.l.Config, destino); rerr != nil {
			return false, rerr
		}
		s.dizf(s.t.MsgConfigIlegivel, destino)
		cfg, temConfig = config.Config{}, false
	}
	s.cfg = cfg
	s.cfg.Idioma = string(s.idiomaResolvido) // grava o idioma em uso na próxima gravação
	if !existe(s.l.Cofre) {
		return !temConfig, nil
	}
	if temConfig && cfg.Protegido && !cfg.ModoSessao {
		return false, nil
	}
	if temConfig {
		s.diz(s.t.MsgCofreForcaProtegido)
	} else {
		s.diz(s.t.MsgConfigSumiuCofre)
	}
	s.cfg.Versao, s.cfg.Protegido, s.cfg.ModoSessao = 1, true, false
	return false, config.Gravar(s.l.Config, s.cfg)
}

// primeiraVez mostra a mensagem de segurança e pergunta pela senha.
func (s *sessao) primeiraVez() (int, bool) {
	s.diz(s.t.MsgSeguranca)
	s.diz("")
	if s.d.Local == layout.LocalPendrive {
		s.diz(s.t.MsgNoPendrive)
	} else {
		s.diz(s.t.MsgNoDisco)
	}
	querSenha := s.sim(s.t.MsgPerguntaSenha)
	cfg := config.Config{Versao: 1, Idioma: string(s.idiomaResolvido)}
	switch {
	case querSenha:
		s.diz(s.t.MsgSemRecuperacao)
		senha, ok := s.senhaNova()
		if !ok {
			return SaidaErro, false
		}
		s.senha = senha
		cfg.Protegido = true
	case s.d.Local == layout.LocalDisco:
		cfg.ModoSessao = true
		s.diz(s.t.MsgModoSessao)
	default:
		cfg.AvisoPendriveVisto = true
		s.diz(s.t.MsgPendriveAberto)
	}
	if err := config.Gravar(s.l.Config, cfg); err != nil {
		s.dizf(s.t.MsgErroGravarConfig, err)
		return SaidaErro, false
	}
	s.cfg = cfg
	return 0, true
}

// abrirClaude garante os programas, abre o proxy local e roda o Claude Code.
func (s *sessao) abrirClaude(cand diag.Candidato) int {
	fimProg := s.etapa("programas: preparar")
	exe, bash, err := s.d.Garantir(s.ctx, cand.Discador, s.somenteLocal, s.sim)
	fimProg(resultadoErro(err))
	switch {
	case errors.Is(err, ErrPrecisaPreparar):
		s.diz(s.t.MsgPrecisaPreparar)
		return SaidaErro
	case err != nil && exe != "" && errors.Is(err, baixar.ErrAtualizacaoSuspeita): // Ruling R7
		s.diz(s.t.MsgAtualizacaoSuspeita)
	case errors.Is(err, baixar.ErrLocalCorrompido) && errors.Is(err, baixar.ErrHashDiferente):
		s.diz(s.t.MsgLocalCorrompidoHash)
		return SaidaErro
	case errors.Is(err, baixar.ErrParado):
		s.diz(s.t.MsgDownloadParado)
		return SaidaErro
	case errors.Is(err, baixar.ErrLocalCorrompido):
		s.dizf(s.t.MsgLocalCorrompido, err)
		return SaidaErro
	case err != nil:
		s.dizf(s.t.MsgErroGarantir, err)
		return SaidaErro
	}
	if fi, err := os.Stat(bash); bash == "" || err != nil || fi.IsDir() { // Ruling R4
		s.diz(s.t.MsgSemBash)
		return SaidaErro
	}

	// Rede insegura (inspecionada ou via Tor) sem credencial: um login novo
	// abriria o navegador do host, FORA do túnel, expondo o login à rede.
	// Recusa e manda preparar numa rede segura (o token já vem de lá).
	if s.redeInsegura && !existe(filepath.Join(s.l.Perfil, ".credentials.json")) {
		s.diz(s.t.MsgLoginInseguro)
		if !s.sim(s.t.PromptLoginMesmoAssim) {
			return SaidaErro
		}
	}

	fimProxy := s.etapa("proxy local: abrir")
	srv, err := s.d.IniciarProxy(cand.Discador) // Ruling R8: token na URL
	fimProxy(resultadoErro(err))
	if err != nil {
		s.dizf(s.t.MsgErroProxy, err)
		return SaidaErro
	}
	defer srv.Fechar()
	if s.d.Rastro != nil {
		srv.AoConectar(func(c proxy.Conexao) {
			if c.Err != nil {
				s.d.Rastro.Nota("proxy local: conexão", fmt.Sprintf("%s, discagem %s, FALHOU: %v",
					c.Alvo, rastro.Duracao(c.Discagem), c.Err))
				return
			}
			s.d.Rastro.Nota("proxy local: conexão", fmt.Sprintf("%s, discagem %s, duração %s, enviados %d B, recebidos %d B",
				c.Alvo, rastro.Duracao(c.Discagem), rastro.Duracao(c.Duracao), c.Enviados, c.Recebidos))
		})
	}
	pediuLogin := make(chan struct{}, 1)
	srv.AoFalhar(func(err error) {
		// Não dá para perguntar com o Claude Code na tela; só registra
		// (uma vez) e avisa ao sair.
		if errors.Is(err, proxy.ErrProxyPedeLogin) {
			select {
			case pediuLogin <- struct{}{}:
			default:
			}
		}
	})

	if err := launch.CriarPastas(s.l); err != nil {
		s.dizf(s.t.MsgErroPastas, err)
		return SaidaErro
	}
	amb := launch.Ambiente(s.l, srv.URLComToken(), bash, os.Environ())
	s.diz(s.t.MsgPrimeiraAbertura)
	s.diz(s.t.MsgLoginNavegador)
	fimClaude := s.etapa("claude: sessão")
	codClaude, err := s.d.Rodar(exe, amb)
	fimClaude(fmt.Sprintf("código de saída %d, %s", codClaude, resultadoErro(err)))
	srv.Fechar() // o Claude terminou: nenhum túnel deve sobrar
	select {
	case <-pediuLogin:
		s.diz(s.t.MsgProxyPediuDurante)
	default:
	}
	if err != nil {
		s.dizf(s.t.MsgErroRodar, err)
		return SaidaErro
	}
	return SaidaOK
}

// apagarSessao apaga (com zeros) perfil, home e temp (modo sessão).
func (s *sessao) apagarSessao() error {
	return errors.Join(cofre.Apagar(s.l.Perfil), s.apagarRastros())
}

// apagarRastros apaga Dados\home e Dados\temp: o Claude Code grava ali
// (temp\claude, home\AppData\Local\claude-cli-nodejs com logs de MCP) e
// nada disso entra no cofre. programas\ fica.
func (s *sessao) apagarRastros() error {
	return errors.Join(cofre.Apagar(filepath.Join(s.l.Dados, "home")), cofre.Apagar(s.l.Temp))
}

// resultadoErro resume um erro para o registro do --debug.
func resultadoErro(err error) string {
	if err != nil {
		return "falhou: " + err.Error()
	}
	return "ok"
}

// fecharRastro fecha o registro do --debug. No modo sessão o arquivo é
// apagado (a sessão não deixa nada no disco), a menos que --manter-log;
// nos outros modos diz onde ele ficou. Não tem segredo: não vai ao cofre.
func (s *sessao) fecharRastro() {
	if s.d.Rastro == nil {
		return
	}
	s.d.Rastro.Nota("fim", s.motivoFim)
	s.d.Rastro.Fechar()
	if s.d.ArquivoRastro == "" {
		return
	}
	if s.cfg.ModoSessao && !s.d.ManterRastro {
		os.Remove(s.d.ArquivoRastro)
		fmt.Fprintln(s.d.Saida, s.t.MsgRastroApagado)
		return
	}
	fmt.Fprintf(s.d.Saida, s.t.MsgRastroGuardado+"\n", s.d.ArquivoRastro)
}
