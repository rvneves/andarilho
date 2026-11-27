package app

import (
	"strings"

	"github.com/rvneves/andarilho/internal/idioma"
)

// Textos reune todas as frases mostradas ao usuario. Cada idioma preenche a
// struct inteira, entao o compilador acusa qualquer frase esquecida.
type Textos struct {
	// Tela gráfica (plano 4b).
	GuiLead               string
	GuiUsarAgora          string
	GuiUsarAgoraDesc      string
	GuiSalvarPendrive     string
	GuiSalvarPendriveDesc string
	GuiGerarZip           string
	GuiGerarZipDesc       string
	GuiRedeBloqueada      string
	GuiRedeBloqueadaDesc  string
	GuiStatusPronto       string
	GuiAjuda              string
	GuiSair               string
	GuiIdioma             string
	GuiEmBreveTitulo      string
	GuiEmBreveTexto       string
	GuiJaAberta           string
	GuiPreparando         string
	GuiErroPreparar       string
	GuiAbrindo            string
	GuiTituloPendrive     string
	GuiTituloZip          string
	GuiCopiando           string
	GuiZipando            string
	GuiExportBaixando     string
	GuiExportOk           string
	GuiExportErro         string

	MsgEnterParaFechar     string
	MsgOpcaoDesconhecida   string
	MsgSemPastaDoExe       string
	MsgAbrindoTor          string
	MsgAbrindoTorPontes    string
	MsgAjuda               string
	MsgAte                 string
	MsgAtualizacaoSuspeita string
	MsgBaixandoAtualizacao string
	MsgBaixandoClaude      string
	MsgCofreAbrir          string
	MsgCofreDanificado     string
	MsgCofreFechar         string
	MsgCofreForcaProtegido string
	MsgCofreGuardado       string
	MsgConferindoClaude    string
	MsgConfigIlegivel      string
	MsgConfigSumiuCofre    string
	MsgDentroDoPerfil      string
	MsgDownloadParado      string
	MsgErroAbrir           string
	MsgErroFechar          string
	MsgErroGarantir        string
	MsgErroGravarConfig    string
	MsgErroLerSenha        string
	MsgErroLimpar          string
	MsgErroPastas          string
	MsgErroProxy           string
	MsgErroRestos          string
	MsgErroRodar           string
	MsgErroTrava           string
	MsgFalhaFecharAntes    string
	MsgFecharVazio         string
	MsgJaAberto            string
	MsgLimpezaIncompleta   string
	MsgLocalCorrompido     string
	MsgLocalCorrompidoHash string
	MsgLoginInseguro       string
	MsgLoginNavegador      string
	MsgMenu                string
	MsgModoSessao          string
	MsgMoverParaRaiz       string
	MsgNoDisco             string
	MsgNoPendrive          string
	MsgPastaAbertaIncerta  string
	MsgPastaAindaAberta    string
	MsgPastaAindaAbertaPC  string
	MsgPendriveAberto      string
	MsgPerguntaAtualizar   string
	MsgPerguntaSenha       string
	MsgPrecisaPreparar     string
	MsgPreparandoGit       string
	MsgPrimeiraAbertura    string
	MsgProxyNaoSuportado   string
	MsgProxyPedeLogin      string
	MsgProxyPediuDurante   string
	MsgProxyRecusou        string
	MsgRastroApagado       string
	MsgRastroGuardado      string
	MsgRastroSemArquivo    string
	MsgRedeInspeciona      string
	MsgSeguranca           string
	MsgSemBash             string
	MsgSemCaminho          string
	MsgSemRecuperacao      string
	MsgSenhaDesisto        string
	MsgSenhaErrada         string
	MsgSenhaVazia          string
	MsgSenhasDiferem       string
	MsgSessaoCaiu          string
	MsgSessaoCaiuSemCofre  string
	MsgSessaoLimpa         string
	MsgTestandoRede        string
	MsgTorConectado        string
	MsgTorFalhou           string
	MsgTorIndisponivel     string
	PromptContinuar        string
	PromptLoginMesmoAssim  string
	PromptSenha            string
	PromptSenhaNova        string
	PromptSenhaProxy       string
	PromptSenhaRepita      string
	PromptUsuarioProxy     string
}

// textosPT devolve as frases em portugues (as mesmas de sempre, vindas das
// constantes deste pacote; as da GUI entram como literais).
func textosPT() Textos {
	return Textos{
		GuiLead:               "Abra o Claude Code em qualquer máquina — sem instalar e sem deixar rastro.",
		GuiUsarAgora:          "Usar agora nesta máquina",
		GuiUsarAgoraDesc:      "Abre o Claude Code já, a partir deste programa.",
		GuiSalvarPendrive:     "Salvar num pendrive",
		GuiSalvarPendriveDesc: "Copia o Andarilho pronto para um pendrive.",
		GuiGerarZip:           "Gerar um ZIP",
		GuiGerarZipDesc:       "Empacota num .zip para levar ou enviar.",
		GuiRedeBloqueada:      "Preparar para rede bloqueada",
		GuiRedeBloqueadaDesc:  "Baixa o Claude agora, inclui o Tor e deixa você já logado nesta rede livre.",
		GuiStatusPronto:       "Pronto. Tor incluído.",
		GuiAjuda:              "Ajuda",
		GuiSair:               "Sair",
		GuiIdioma:             "Idioma",
		GuiEmBreveTitulo:      "Em breve",
		GuiEmBreveTexto:       "Salvar no pendrive e gerar ZIP chegam no próximo passo do Andarilho.",
		GuiJaAberta:           "O Andarilho já está aberto nesta máquina.",
		GuiPreparando:         "Preparando nesta máquina… não feche a janela.",
		GuiErroPreparar:       "Não consegui baixar o Claude Code nesta rede. Prepare numa rede sem bloqueio e tente de novo.",
		GuiAbrindo:            "Abrindo o Claude Code…",
		GuiTituloPendrive:     "Escolha o pendrive ou a pasta de destino",
		GuiTituloZip:          "Salvar o ZIP como…",
		GuiCopiando:           "Copiando para o pendrive…",
		GuiZipando:            "Gerando o ZIP…",
		GuiExportBaixando:     "Baixando o Claude Code para o pacote…",
		GuiExportOk:           "Pronto! Salvo em:",
		GuiExportErro:         "Não consegui exportar. Confira se há espaço no destino e tente de novo.",
		MsgEnterParaFechar:     MsgEnterParaFechar,
		MsgOpcaoDesconhecida:   MsgOpcaoDesconhecida,
		MsgSemPastaDoExe:       MsgSemPastaDoExe,
		MsgAbrindoTor:          msgAbrindoTor,
		MsgAbrindoTorPontes:    msgAbrindoTorPontes,
		MsgAjuda:               msgAjuda,
		MsgAte:                 msgAte,
		MsgAtualizacaoSuspeita: msgAtualizacaoSuspeita,
		MsgBaixandoAtualizacao: msgBaixandoAtualizacao,
		MsgBaixandoClaude:      msgBaixandoClaude,
		MsgCofreAbrir:          msgCofreAbrir,
		MsgCofreDanificado:     msgCofreDanificado,
		MsgCofreFechar:         msgCofreFechar,
		MsgCofreForcaProtegido: msgCofreForcaProtegido,
		MsgCofreGuardado:       msgCofreGuardado,
		MsgConferindoClaude:    msgConferindoClaude,
		MsgConfigIlegivel:      msgConfigIlegivel,
		MsgConfigSumiuCofre:    msgConfigSumiuCofre,
		MsgDentroDoPerfil:      msgDentroDoPerfil,
		MsgDownloadParado:      msgDownloadParado,
		MsgErroAbrir:           msgErroAbrir,
		MsgErroFechar:          msgErroFechar,
		MsgErroGarantir:        msgErroGarantir,
		MsgErroGravarConfig:    msgErroGravarConfig,
		MsgErroLerSenha:        msgErroLerSenha,
		MsgErroLimpar:          msgErroLimpar,
		MsgErroPastas:          msgErroPastas,
		MsgErroProxy:           msgErroProxy,
		MsgErroRestos:          msgErroRestos,
		MsgErroRodar:           msgErroRodar,
		MsgErroTrava:           msgErroTrava,
		MsgFalhaFecharAntes:    msgFalhaFecharAntes,
		MsgFecharVazio:         msgFecharVazio,
		MsgJaAberto:            msgJaAberto,
		MsgLimpezaIncompleta:   msgLimpezaIncompleta,
		MsgLocalCorrompido:     msgLocalCorrompido,
		MsgLocalCorrompidoHash: msgLocalCorrompidoHash,
		MsgLoginInseguro:       msgLoginInseguro,
		MsgLoginNavegador:      msgLoginNavegador,
		MsgMenu:                msgMenu,
		MsgModoSessao:          msgModoSessao,
		MsgMoverParaRaiz:       msgMoverParaRaiz,
		MsgNoDisco:             msgNoDisco,
		MsgNoPendrive:          msgNoPendrive,
		MsgPastaAbertaIncerta:  msgPastaAbertaIncerta,
		MsgPastaAindaAberta:    msgPastaAindaAberta,
		MsgPastaAindaAbertaPC:  msgPastaAindaAbertaPC,
		MsgPendriveAberto:      msgPendriveAberto,
		MsgPerguntaAtualizar:   msgPerguntaAtualizar,
		MsgPerguntaSenha:       msgPerguntaSenha,
		MsgPrecisaPreparar:     msgPrecisaPreparar,
		MsgPreparandoGit:       msgPreparandoGit,
		MsgPrimeiraAbertura:    msgPrimeiraAbertura,
		MsgProxyNaoSuportado:   msgProxyNaoSuportado,
		MsgProxyPedeLogin:      msgProxyPedeLogin,
		MsgProxyPediuDurante:   msgProxyPediuDurante,
		MsgProxyRecusou:        msgProxyRecusou,
		MsgRastroApagado:       msgRastroApagado,
		MsgRastroGuardado:      msgRastroGuardado,
		MsgRastroSemArquivo:    msgRastroSemArquivo,
		MsgRedeInspeciona:      msgRedeInspeciona,
		MsgSeguranca:           msgSeguranca,
		MsgSemBash:             msgSemBash,
		MsgSemCaminho:          msgSemCaminho,
		MsgSemRecuperacao:      msgSemRecuperacao,
		MsgSenhaDesisto:        msgSenhaDesisto,
		MsgSenhaErrada:         msgSenhaErrada,
		MsgSenhaVazia:          msgSenhaVazia,
		MsgSenhasDiferem:       msgSenhasDiferem,
		MsgSessaoCaiu:          msgSessaoCaiu,
		MsgSessaoCaiuSemCofre:  msgSessaoCaiuSemCofre,
		MsgSessaoLimpa:         msgSessaoLimpa,
		MsgTestandoRede:        msgTestandoRede,
		MsgTorConectado:        msgTorConectado,
		MsgTorFalhou:           msgTorFalhou,
		MsgTorIndisponivel:     msgTorIndisponivel,
		PromptContinuar:        promptContinuar,
		PromptLoginMesmoAssim:  promptLoginMesmoAssim,
		PromptSenha:            promptSenha,
		PromptSenhaNova:        promptSenhaNova,
		PromptSenhaProxy:       promptSenhaProxy,
		PromptSenhaRepita:      promptSenhaRepita,
		PromptUsuarioProxy:     promptUsuarioProxy,
	}
}

// verbos extrai a sequencia de verbos de formato de s (ex.: "Erro %v e %s" ->
// "%v%s"), para comparar PT e EN. Usado nos testes.
func verbos(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' || i+1 >= len(s) {
			continue
		}
		j := i + 1
		if s[j] == '%' {
			i = j
			continue
		}
		for j < len(s) && strings.IndexByte("0123456789.+-# ", s[j]) >= 0 {
			j++
		}
		if j < len(s) {
			b.WriteByte('%')
			b.WriteByte(s[j])
			i = j
		}
	}
	return b.String()
}

// catalogo devolve os textos do idioma pedido (EN, senão PT).
func catalogo(i idioma.Idioma) Textos {
	if i == idioma.EN {
		return textosEN()
	}
	return textosPT()
}

// Catalogo expõe os textos de um idioma para o cmd (ajuda, erros de opção).
func Catalogo(i idioma.Idioma) Textos { return catalogo(i) }
