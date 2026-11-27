//go:build !windows

package cofre

import (
	"os"
	"path/filepath"
)

// renomear troca o cofre antigo pelo novo e sincroniza o diretório para a
// troca chegar ao disco antes de Fechar apagar a pasta.
func renomear(de, para string) error {
	if err := os.Rename(de, para); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(para))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
