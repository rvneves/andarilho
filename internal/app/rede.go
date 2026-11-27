package app

import (
	"strings"

	"github.com/rvneves/andarilho/internal/diag"
	"github.com/rvneves/andarilho/internal/proxy"
)

func temBasic(esq []string) bool {
	for _, e := range esq {
		if strings.EqualFold(e, "Basic") {
			return true
		}
	}
	return false
}

// pedeLogin devolve o primeiro resultado com PedeLogin (Ruling R10: checar
// PedeLogin antes de olhar a Etapa).
func pedeLogin(res []diag.Resultado) (diag.Resultado, bool) {
	for _, r := range res {
		if r.PedeLogin {
			return r, true
		}
	}
	return diag.Resultado{}, false
}

// escolherCaminho (passo 5) roda o diagnóstico até achar um caminho ou o
// usuário desistir. O login do proxy de cima é pedido no máximo uma vez
// por execução e só se o proxy aceitar Basic (Ruling R8).
func (s *sessao) escolherCaminho() (diag.Candidato, int, bool) {
	var login *diag.Login
	jaPediu, avisouNaoSuportado, avisouRecusa := false, false, false
	for {
		s.diz(s.t.MsgTestandoRede)
		cand, res, ok := s.d.Diagnosticar(s.ctx, s.l.Perfil, login)
		if ok {
			for _, r := range res {
				if r.Inspecionada {
					s.redeInsegura = true // a rede inspeciona mesmo o caminho que funciona
				}
			}
			diag.LembrarCaminho(s.l.Perfil, cand.Nome) // falha aqui só perde a preferência
			return cand, 0, true
		}
		if _, ok := pedeLogin(res); ok && login != nil && !avisouRecusa {
			// já mandamos usuário e senha e o proxy pediu de novo
			avisouRecusa = true
			s.diz(s.t.MsgProxyRecusou)
		}
		if r, ok := pedeLogin(res); ok && !jaPediu && login == nil {
			if temBasic(r.Esquemas) {
				jaPediu = true
				if l := s.pedirLoginProxy(); l != nil {
					login = l
					continue // tenta de novo uma vez, com o login
				}
			} else if !avisouNaoSuportado {
				avisouNaoSuportado = true
				esq := strings.Join(r.Esquemas, ", ")
				if esq == "" {
					esq = "nenhum informado"
				}
				s.dizf(s.t.MsgProxyNaoSuportado, esq)
			}
		}
		s.diz(s.t.MsgSemCaminho)
		vistas := map[string]bool{}
		for _, r := range res {
			if f := r.Frase(); !vistas[f] {
				vistas[f] = true
				s.dizf("  - %s", f)
			}
		}
		for _, r := range res {
			if r.Inspecionada {
				s.diz(s.t.MsgRedeInspeciona)
				break
			}
		}
		switch s.menuSemCaminho() {
		case acaoTentar:
			continue
		case acaoTor:
			if cand, ok := s.viaTor(res); ok {
				return cand, 0, true
			}
			// o Tor não passou: volta ao menu
		default: // acaoSair
			return diag.Candidato{}, SaidaSemRede, false
		}
	}
}

type acaoMenu int

const (
	acaoSair acaoMenu = iota
	acaoTentar
	acaoTor
)

// menuSemCaminho mostra "1 tentar de novo  2 passar pelo Tor  0 sair".
// As opções 3–4 (servidor, IA offline) entram nos planos 2b e 3.
func (s *sessao) menuSemCaminho() acaoMenu {
	for {
		resp, ok := s.pergunta(s.t.MsgMenu)
		if !ok {
			return acaoSair
		}
		switch resp {
		case "1":
			return acaoTentar
		case "2":
			return acaoTor
		case "0":
			return acaoSair
		}
	}
}

// viaTor sobe o Tor e devolve um candidato que disca pelo SOCKS5 dele. Em
// caso de sucesso, marca a sessão como só-local (regra de estágio) e guarda
// o encerrador do Tor para a saída.
func (s *sessao) viaTor(res []diag.Resultado) (diag.Candidato, bool) {
	if s.d.AbrirTor == nil {
		s.diz(s.t.MsgTorIndisponivel)
		return diag.Candidato{}, false
	}
	s.redeInsegura = true // sair por Tor é escolha de rede hostil
	pularDireto := false
	for _, r := range res {
		if r.Inspecionada || r.Bloqueado {
			pularDireto = true
		}
	}
	if pularDireto {
		s.diz(s.t.MsgAbrindoTorPontes)
	} else {
		s.diz(s.t.MsgAbrindoTor)
	}
	socks, transporte, parar, err := s.d.AbrirTor(s.ctx, pularDireto)
	if err != nil {
		s.diz(s.t.MsgTorFalhou)
		return diag.Candidato{}, false
	}
	s.pararTor = parar
	s.somenteLocal = true
	diag.LembrarCaminho(s.l.Perfil, "tor:"+transporte)
	s.d.Rastro.Nota("tor", "conectado via "+transporte)
	s.diz(s.t.MsgTorConectado)
	return diag.Candidato{Nome: "tor:" + transporte, Discador: proxy.SOCKS5{Endereco: socks}}, true
}

// pedirLoginProxy pede usuário e senha do proxy de cima; nil = pulou.
func (s *sessao) pedirLoginProxy() *diag.Login {
	s.diz(s.t.MsgProxyPedeLogin)
	usuario, ok := s.pergunta(s.t.PromptUsuarioProxy)
	if !ok || usuario == "" {
		return nil
	}
	senha, err := s.d.Senha(s.t.PromptSenhaProxy)
	if err != nil {
		s.dizf(s.t.MsgErroLerSenha, err)
		return nil
	}
	l := &diag.Login{Usuario: usuario, Senha: string(senha)}
	clear(senha)
	return l
}
