// Package rastro grava o registro de diagnóstico do --debug: uma linha por
// etapa, com o tempo desde o início e a duração. Nada de senha, token ou
// login de proxy: quem chama não passa segredos e, por garantia, todo texto
// passa por Limpar antes de ir para o arquivo.
//
// Um *Rastro nil é válido e não faz nada (sem --debug).
package rastro

import (
	"fmt"
	"io"
	"regexp"
	"sync"
	"time"
)

// Rastro escreve as linhas do registro. Seguro para uso concorrente.
type Rastro struct {
	mu     sync.Mutex
	w      io.Writer
	agora  func() time.Time
	inicio time.Time
}

// Novo começa um registro em w; agora é o relógio (time.Now fora dos testes).
func Novo(w io.Writer, agora func() time.Time) *Rastro {
	r := &Rastro{w: w, agora: agora}
	r.inicio = agora()
	fmt.Fprintf(w, "# Andarilho --debug, início %s\n", r.inicio.Format("2006-01-02 15:04:05.000 -0700"))
	return r
}

// Nota registra um fato (sem duração).
func (r *Rastro) Nota(etapa, detalhe string) {
	if r == nil {
		return
	}
	r.linha(r.agora(), "", etapa, detalhe)
}

// Erro registra um erro (texto limpo de credenciais).
func (r *Rastro) Erro(etapa string, err error) {
	if r == nil || err == nil {
		return
	}
	r.linha(r.agora(), "", etapa, "ERRO: "+err.Error())
}

// Etapa marca o começo de uma etapa; a função devolvida registra o fim com
// a duração e o resultado.
func (r *Rastro) Etapa(nome string) func(resultado string) {
	if r == nil {
		return func(string) {}
	}
	ini := r.agora()
	return func(resultado string) {
		fim := r.agora()
		r.linha(fim, Duracao(fim.Sub(ini)), nome, resultado)
	}
}

// Fechar fecha o arquivo, se o destino for um.
func (r *Rastro) Fechar() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.w.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

func (r *Rastro) linha(t time.Time, dur, etapa, detalhe string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if dur != "" {
		dur = "[" + dur + "] "
	}
	fmt.Fprintf(r.w, "+%.3fs  %s%s: %s\n", t.Sub(r.inicio).Seconds(), dur, etapa, Limpar(detalhe))
}

// Duracao formata: até 10 s em milissegundos, acima em segundos.
func Duracao(d time.Duration) string {
	if d < 10*time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
}

var (
	reUsuarioURL = regexp.MustCompile(`://[^/@\s]+@`)
	reAuth       = regexp.MustCompile(`(?i)((?:proxy-)?authorization:)\s*\S+(?:\s+\S+)?`)
)

// Limpar tira usuário:senha de URLs e o valor de cabeçalhos Authorization.
func Limpar(s string) string {
	s = reUsuarioURL.ReplaceAllString(s, "://***@")
	return reAuth.ReplaceAllString(s, "$1 ***")
}
