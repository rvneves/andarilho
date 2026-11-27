package app

import (
	"bytes"
	"errors"
	"os"

	"github.com/rvneves/andarilho/internal/cofre"
	"github.com/rvneves/andarilho/internal/layout"
)

func existe(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// senhaNova pede a senha duas vezes até conferirem (3 tentativas).
func (s *sessao) senhaNova() ([]byte, bool) {
	for i := 0; i < tentativasSenha; i++ {
		a, err := s.d.Senha(s.t.PromptSenhaNova)
		if err != nil {
			s.dizf(s.t.MsgErroLerSenha, err)
			return nil, false
		}
		if len(a) == 0 {
			s.diz(s.t.MsgSenhaVazia)
			continue
		}
		b, err := s.d.Senha(s.t.PromptSenhaRepita)
		if err != nil {
			clear(a)
			s.dizf(s.t.MsgErroLerSenha, err)
			return nil, false
		}
		igual := bytes.Equal(a, b)
		clear(b)
		if igual {
			return a, true
		}
		clear(a)
		s.diz(s.t.MsgSenhasDiferem)
	}
	return nil, false
}

// senhaDoCofre pede a senha até ela abrir o cofre existente (3 tentativas),
// conferindo com cofre.ConferirSenha. Não altera nada no disco.
func (s *sessao) senhaDoCofre() ([]byte, int, bool) {
	for i := 0; i < tentativasSenha; i++ {
		p, err := s.d.Senha(s.t.PromptSenha)
		if err != nil {
			s.dizf(s.t.MsgErroLerSenha, err)
			return nil, SaidaErro, false
		}
		err = cofre.ConferirSenha(s.l.Cofre, p)
		if err == nil {
			return p, 0, true
		}
		clear(p)
		if errors.Is(err, cofre.ErrFormato) {
			s.dizf(s.t.MsgCofreDanificado, s.l.Cofre)
			return nil, SaidaErro, false
		}
		if !errors.Is(err, cofre.ErrSenhaErrada) {
			s.dizf(s.t.MsgErroAbrir, err)
			return nil, SaidaErro, false
		}
		s.diz(s.t.MsgSenhaErrada)
	}
	s.diz(s.t.MsgSenhaDesisto)
	return nil, SaidaErro, false
}

// recuperarSessaoAnterior trata um perfil que ficou aberto (sessão que
// caiu): Protegido → guarda no cofre antes de seguir; ModoSessao → apaga.
// Ruling R6: erro em PastaAberta conta como aberta.
func (s *sessao) recuperarSessaoAnterior() (int, bool) {
	if s.cfg.ModoSessao {
		// a limpeza roda sempre no início; é barata e cobre home/temp
		if aberta, _ := cofre.PastaAberta(s.l.Perfil); aberta {
			s.diz(s.t.MsgSessaoLimpa)
		}
		if err := s.apagarSessao(); err != nil {
			s.dizf(s.t.MsgErroLimpar, err)
		}
		return 0, true
	}
	if !s.cfg.Protegido {
		return 0, true
	}
	// home e temp nunca entram no cofre: o que sobrou de uma sessão que
	// caiu é apagado já (Important 2 da revisão).
	if err := s.apagarRastros(); err != nil {
		s.dizf(s.t.MsgErroLimpar, err)
	}
	aberta, err := cofre.PastaAberta(s.l.Perfil)
	if err != nil {
		s.dizf(s.t.MsgPastaAbertaIncerta, err)
		aberta = true
	}
	if !aberta {
		return 0, true
	}
	var senha []byte
	if existe(s.l.Cofre) {
		s.diz(s.t.MsgSessaoCaiu)
		var cod int
		var ok bool
		if senha, cod, ok = s.senhaDoCofre(); !ok {
			return cod, false
		}
	} else {
		s.diz(s.t.MsgSessaoCaiuSemCofre)
		var ok bool
		if senha, ok = s.senhaNova(); !ok {
			return SaidaErro, false
		}
	}
	s.senha = senha // reaproveitada para abrir de novo no passo 4
	s.diz(s.t.MsgCofreFechar)
	err = s.fechar(senha)
	switch {
	case errors.Is(err, cofre.ErrPastaAindaAberta):
		// guardado no cofre, mas a pasta segue inteira: não abre por cima
		s.avisarPastaAindaAberta()
		return SaidaErro, false
	case errors.Is(err, cofre.ErrLimpezaIncompleta):
		// guardado e pasta vazia; só restos na lixeira: segue
	case err != nil:
		s.dizf(s.t.MsgFalhaFecharAntes, err)
		return SaidaErro, false
	}
	return 0, true
}

// abrirCofre (passo 4): Protegido com cofre existente → pede a senha (se
// ainda não tem) e abre. Protegido sem cofre (primeiro uso) → só garante a
// senha para o Fechar do fim.
func (s *sessao) abrirCofre() (int, bool) {
	if !s.cfg.Protegido {
		return 0, true
	}
	if !existe(s.l.Cofre) {
		if s.senha == nil {
			senha, ok := s.senhaNova()
			if !ok {
				return SaidaErro, false
			}
			s.senha = senha
		}
		return 0, true
	}
	if s.senha == nil {
		senha, cod, ok := s.senhaDoCofre()
		if !ok {
			return cod, false
		}
		s.senha = senha
	}
	s.diz(s.t.MsgCofreAbrir)
	if err := cofre.Abrir(s.l.Cofre, s.l.Perfil, s.senha); err != nil {
		if errors.Is(err, cofre.ErrFormato) {
			s.dizf(s.t.MsgCofreDanificado, s.l.Cofre)
		} else {
			s.dizf(s.t.MsgErroAbrir, err)
		}
		return SaidaErro, false
	}
	return 0, true
}

// encerrar (passo 7) roda depois que o Claude Code terminou: guarda no
// cofre ou apaga a sessão. false = algo falhou (já avisado).
func (s *sessao) encerrar() bool {
	ok := true
	switch {
	case s.cfg.Protegido:
		s.diz(s.t.MsgCofreFechar)
		err := s.fechar(s.senha)
		clear(s.senha) // Ruling R6: zerar depois do Fechar
		s.senha = nil
		switch {
		case errors.Is(err, cofre.ErrPastaVazia):
			s.diz(s.t.MsgFecharVazio)
		case errors.Is(err, cofre.ErrPastaAindaAberta):
			s.avisarPastaAindaAberta()
			ok = false
		case errors.Is(err, cofre.ErrLimpezaIncompleta):
			// cofre gravado e conferido: não é erro
			s.diz(s.t.MsgLimpezaIncompleta)
		case err != nil:
			s.dizf(s.t.MsgErroFechar, err, s.l.Perfil)
			ok = false
		default:
			s.diz(s.t.MsgCofreGuardado)
		}
		if err := s.apagarRastros(); err != nil {
			s.dizf(s.t.MsgErroLimpar, err)
			ok = false
		}
	case s.cfg.ModoSessao:
		if err := s.apagarSessao(); err != nil {
			s.dizf(s.t.MsgErroLimpar, err)
			ok = false
		}
	}
	return ok
}

// avisarPastaAindaAberta: só fala de pendrive quando roda de um.
func (s *sessao) avisarPastaAindaAberta() {
	if s.d.Local == layout.LocalPendrive {
		s.dizf(s.t.MsgPastaAindaAberta, s.l.Perfil)
		return
	}
	s.dizf(s.t.MsgPastaAindaAbertaPC, s.l.Perfil)
}

// fechar usa Deps.Fechar (testes) ou cofre.Fechar.
func (s *sessao) fechar(senha []byte) error {
	if s.d.Fechar != nil {
		return s.d.Fechar(s.l.Perfil, s.l.Cofre, senha)
	}
	return cofre.Fechar(s.l.Perfil, s.l.Cofre, senha)
}
