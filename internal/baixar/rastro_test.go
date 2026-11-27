package baixar

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rvneves/andarilho/internal/rastro"
)

func TestClaudeRegistraEtapasNoRastro(t *testing.T) {
	srv := servidorClaude("2.0.1\n", map[string][]byte{"2.0.1": []byte("exe201")})
	defer srv.Close()
	dir := t.TempDir()
	var buf bytes.Buffer
	c := Claude{Base: srv.URL, Cli: srv.Client(), Rastro: rastro.Novo(&buf, time.Now)}
	if _, _, err := c.Garantir(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"claude: consultar versão", "claude: baixar 2.0.1"} {
		if !strings.Contains(buf.String(), e) {
			t.Errorf("faltou %q no registro:\n%s", e, buf.String())
		}
	}
	buf.Reset()
	if _, _, err := c.Garantir(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "claude: conferir hash da versão local 2.0.1") {
		t.Errorf("faltou a conferência do selo:\n%s", buf.String())
	}
}

func TestGitRegistraBaixarEExtrair(t *testing.T) {
	corpo := []byte("fake-7z-exe")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(corpo) }))
	defer srv.Close()
	var buf bytes.Buffer
	g := Gerenciador{Url: srv.URL, SHA256: sha(corpo), Rastro: rastro.Novo(&buf, time.Now),
		Extrair: func(ctx context.Context, arq, destino string) error {
			os.MkdirAll(filepath.Join(destino, "bin"), 0o755)
			return os.WriteFile(filepath.Join(destino, "bin", "bash.exe"), nil, 0o755)
		}}
	if _, err := g.Git(context.Background(), srv.Client(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"git: baixar", "git: extrair"} {
		if !strings.Contains(buf.String(), e) {
			t.Errorf("faltou %q no registro:\n%s", e, buf.String())
		}
	}
}
