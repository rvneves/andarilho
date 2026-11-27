// Package layout define onde ficam os dados do Andarilho: tudo ao lado do exe.
package layout

import (
	"os"
	"path/filepath"
)

// Layout reune os caminhos usados pelo Andarilho.
type Layout struct {
	ExeDir, Dados, Perfil, Temp, Programas, Trabalho, Cofre, Config, Trava string
}

// Novo monta o layout a partir do caminho do exe.
func Novo(exePath string) Layout {
	exeDir := filepath.Dir(exePath)
	dados := filepath.Join(exeDir, "Andarilho-dados")
	return Layout{
		ExeDir:    exeDir,
		Dados:     dados,
		Perfil:    filepath.Join(dados, "perfil"),
		Temp:      filepath.Join(dados, "temp"),
		Programas: filepath.Join(dados, "programas"),
		Trabalho:  filepath.Join(exeDir, "Andarilho-trabalho"),
		Cofre:     filepath.Join(dados, "perfil.cofre"),
		Config:    filepath.Join(dados, "config.json"),
		Trava:     filepath.Join(dados, "andarilho.lock"),
	}
}

// Local indica onde o exe esta rodando.
type Local int

const (
	LocalPendrive Local = iota
	LocalDisco
)

const driveRemovable = 2

// DetectarLocal classifica a unidade do exe; tipo e windows.GetDriveType.
func DetectarLocal(exeDir string, tipo func(raiz string) uint32) Local {
	raiz := filepath.VolumeName(exeDir) + `\`
	if tipo(raiz) == driveRemovable {
		return LocalPendrive
	}
	return LocalDisco
}

// Criar cria as pastas de dados e de trabalho.
func (l Layout) Criar() error {
	for _, d := range []string{l.Dados, l.Perfil, l.Temp, l.Programas, l.Trabalho} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
