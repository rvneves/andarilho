// Package exportar copia ou zipa o Andarilho para um pendrive ou arquivo,
// reportando o progresso em bytes.
package exportar

import (
	"archive/zip"
	"io"
	"os"
	"path"
	"path/filepath"
)

// Item é um arquivo a exportar: Origem é o caminho no disco; Destino é o
// caminho relativo dentro do pacote (ex.: "andarilho.exe",
// "Andarilho-dados/programas/claude/2.1.332/claude.exe").
type Item struct {
	Origem, Destino string
}

// Total soma os tamanhos dos itens (bytes).
func Total(itens []Item) (int64, error) {
	var t int64
	for _, it := range itens {
		fi, err := os.Stat(it.Origem)
		if err != nil {
			return 0, err
		}
		t += fi.Size()
	}
	return t, nil
}

// Copiar copia os itens para destDir (preservando o Destino relativo), chamando
// progresso(feitos, total) em bytes ao longo do caminho.
func Copiar(destDir string, itens []Item, progresso func(feitos, total int64)) error {
	total, err := Total(itens)
	if err != nil {
		return err
	}
	var feitos int64
	chama(progresso, 0, total)
	for _, it := range itens {
		alvo := filepath.Join(destDir, filepath.FromSlash(it.Destino))
		if err := os.MkdirAll(filepath.Dir(alvo), 0o755); err != nil {
			return err
		}
		if err := copiarArquivo(it.Origem, alvo, &feitos, total, progresso); err != nil {
			return err
		}
	}
	chama(progresso, total, total)
	return nil
}

// Zipar grava um .zip em destFile com os itens, chamando progresso em bytes.
func Zipar(destFile string, itens []Item, progresso func(feitos, total int64)) error {
	total, err := Total(itens)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destFile), 0o755); err != nil {
		return err
	}
	f, err := os.Create(destFile)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	var feitos int64
	chama(progresso, 0, total)
	for _, it := range itens {
		w, err := zw.Create(path.Clean(it.Destino))
		if err != nil {
			zw.Close()
			return err
		}
		if err := escrever(it.Origem, w, &feitos, total, progresso); err != nil {
			zw.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	chama(progresso, total, total)
	return nil
}

func copiarArquivo(origem, alvo string, feitos *int64, total int64, progresso func(int64, int64)) error {
	dst, err := os.Create(alvo)
	if err != nil {
		return err
	}
	defer dst.Close()
	return escrever(origem, dst, feitos, total, progresso)
}

// escrever copia origem para w em blocos, somando o progresso.
func escrever(origem string, w io.Writer, feitos *int64, total int64, progresso func(int64, int64)) error {
	src, err := os.Open(origem)
	if err != nil {
		return err
	}
	defer src.Close()
	buf := make([]byte, 1<<20)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			*feitos += int64(n)
			chama(progresso, *feitos, total)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func chama(progresso func(int64, int64), feitos, total int64) {
	if progresso != nil {
		progresso(feitos, total)
	}
}

// ItensDePasta lista todos os arquivos sob raiz como Itens, com o Destino
// montado a partir de prefixo + caminho relativo (sempre com "/").
func ItensDePasta(raiz, prefixo string) ([]Item, error) {
	var itens []Item
	err := filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(raiz, p)
		if err != nil {
			return err
		}
		itens = append(itens, Item{Origem: p, Destino: path.Join(prefixo, filepath.ToSlash(rel))})
		return nil
	})
	return itens, err
}
