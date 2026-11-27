package app

import (
	"context"
	"path/filepath"

	"github.com/rvneves/andarilho/internal/idioma"
	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/proxy"
)

// PrecisaPreparar diz se ainda falta baixar o Claude Code ou o Git portátil
// (primeira execução). A tela gráfica usa isto para mostrar o progresso do
// download antes de abrir a sessão.
func PrecisaPreparar(l layout.Layout) bool {
	m, _ := filepath.Glob(filepath.Join(l.Programas, "claude", "*", "claude.exe"))
	return len(m) == 0 || !existe(filepath.Join(l.Programas, "git", "bin", "bash.exe"))
}

// PrepararBinarios baixa o Claude Code e o Git por uma conexão direta (rede
// livre), chamando diz a cada etapa ("Baixando o Claude Code…", "Preparando o
// Git…") para a tela gráfica mostrar o andamento. Numa rede que bloqueia o
// download, devolve erro — a preparação é feita numa rede sem bloqueio.
func PrepararBinarios(ctx context.Context, l layout.Layout, id idioma.Idioma, diz func(string)) error {
	_, _, err := garantirReal(ctx, l, proxy.Direto{}, func(string) bool { return false }, diz, nil, false, catalogo(id))
	return err
}
