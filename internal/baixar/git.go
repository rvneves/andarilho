package baixar

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/rvneves/andarilho/internal/rastro"
)

// timeoutExtrair limita so a extracao do PortableGit; o download nao tem
// limite total, so o de parada (tempoParada), e retoma de onde parou.
const timeoutExtrair = 20 * time.Minute

// Gerenciador permite trocar origem, hash e extracao (usado em testes).
// Campos vazios usam os valores fixos de fixos.go e a extracao real.
type Gerenciador struct {
	Url, SHA256 string
	Extrair     func(ctx context.Context, arquivo, destino string) error
	// Rastro recebe o tempo de cada etapa (--debug); nil = sem registro.
	Rastro *rastro.Rastro
}

// GitCmdDir e a pasta cmd do PortableGit, que a Task 11 poe no PATH.
func GitCmdDir(dir string) string { return filepath.Join(dir, "git", "cmd") }

// Git garante o PortableGit fixado em dir\git e devolve dir\git\bin\bash.exe.
func Git(ctx context.Context, cli *http.Client, dir string) (string, error) {
	return Gerenciador{}.Git(ctx, cli, dir)
}

func extrairReal(ctx context.Context, arquivo, destino string) error {
	out, err := exec.CommandContext(ctx, arquivo, "-y", "-o"+destino).CombinedOutput()
	if err != nil {
		return fmt.Errorf("extrair PortableGit: %w: %s", err, out)
	}
	return nil
}

// Git faz o mesmo que a funcao de pacote Git, com os campos do Gerenciador.
func (g Gerenciador) Git(ctx context.Context, cli *http.Client, dir string) (string, error) {
	url, sum, extrair := g.Url, g.SHA256, g.Extrair
	if url == "" {
		url = GitURL
	}
	if sum == "" {
		sum = GitSHA256
	}
	if extrair == nil {
		extrair = extrairReal
	}
	destino := filepath.Join(dir, "git")
	bash := filepath.Join(destino, "bin", "bash.exe")
	if _, err := os.Stat(bash); err == nil {
		if m, _ := os.ReadFile(filepath.Join(destino, "VERSAO")); strings.TrimSpace(string(m)) == GitVersao {
			return bash, nil
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	arq := filepath.Join(dir, fmt.Sprintf("PortableGit-%s-64-bit.7z.exe", GitVersao))
	fim := g.Rastro.Etapa("git: baixar " + GitVersao)
	err := Arquivo(ctx, cli, url, arq, sum)
	fim(resultado(err))
	if err != nil {
		return "", err
	}
	defer os.Remove(arq)
	// extrai numa pasta temporaria para nunca deixar um git pela metade.
	tmp := destino + ".parcial"
	os.RemoveAll(tmp)
	ctx, cancel := context.WithTimeout(ctx, timeoutExtrair)
	defer cancel()
	fim = g.Rastro.Etapa("git: extrair")
	err = extrair(ctx, arq, tmp)
	fim(resultado(err))
	if err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(tmp, "VERSAO"), []byte(GitVersao), 0o644); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	os.RemoveAll(destino)
	if err := os.Rename(tmp, destino); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	if _, err := os.Stat(bash); err != nil {
		return "", fmt.Errorf("PortableGit extraido sem bin/bash.exe: %w", err)
	}
	return bash, nil
}
