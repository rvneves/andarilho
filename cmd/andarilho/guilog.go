package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rvneves/andarilho/internal/layout"
)

// guiLog é um registro simples do fluxo da tela gráfica (janela, preparo,
// handoff para o console), em Andarilho-dados\logs\gui-<data>.txt. Sem senhas
// nem tokens — só os passos. Nil-safe: um *guiLog nil vira no-op.
type guiLog struct {
	f      *os.File
	inicio time.Time
}

func novoGUILog(l layout.Layout) *guiLog {
	dir := filepath.Join(l.Dados, "logs")
	if os.MkdirAll(dir, 0o755) != nil {
		return nil
	}
	f, err := os.Create(filepath.Join(dir, "gui-"+time.Now().Format("20060102-150405")+".txt"))
	if err != nil {
		return nil
	}
	g := &guiLog{f: f, inicio: time.Now()}
	g.linha("inicio da tela gráfica")
	return g
}

func (g *guiLog) linha(formato string, a ...any) {
	if g == nil || g.f == nil {
		return
	}
	d := time.Since(g.inicio).Seconds()
	fmt.Fprintf(g.f, "+%7.3fs  %s\n", d, fmt.Sprintf(formato, a...))
}

func (g *guiLog) fechar() {
	if g != nil && g.f != nil {
		g.linha("fim")
		g.f.Close()
	}
}
