// Package config guarda as preferencias do Andarilho e a trava de instancia unica.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config e gravada em Andarilho-dados\config.json.
type Config struct {
	Versao             int  `json:"versao"`
	Protegido          bool `json:"protegido"`
	AvisoPendriveVisto bool   `json:"avisoPendriveVisto"`
	ModoSessao         bool   `json:"modoSessao"`
	Idioma             string `json:"idioma,omitempty"`
}

// ErrJaAberto indica que outra instancia do Andarilho segura a trava.
var ErrJaAberto = errors.New("andarilho: ja existe outra instancia aberta")

// Ler le a config. O bool informa se o arquivo existia.
func Ler(caminho string) (Config, bool, error) {
	b, err := os.ReadFile(caminho)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, false, nil
	}
	if err != nil {
		return Config{}, false, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, true, err
	}
	return c, true, nil
}

// Gravar grava a config de forma atomica (.tmp + rename).
func Gravar(caminho string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return err
	}
	tmp := caminho + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, caminho); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
