package baixar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func sha(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func TestArquivoHashCerto(t *testing.T) {
	corpo := []byte("conteudo")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(corpo) }))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo)); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != string(corpo) {
		t.Fatal("conteudo diferente")
	}
	if _, err := os.Stat(dest + ".parcial"); err == nil {
		t.Fatal(".parcial sobrou")
	}
}

func TestArquivoHashErradoApaga(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha([]byte("outro")))
	if err != ErrHashDiferente {
		t.Fatalf("err=%v", err)
	}
	for _, p := range []string{dest, dest + ".parcial"} {
		if _, e := os.Stat(p); e == nil {
			t.Fatalf("%s existe", p)
		}
	}
}

func TestArquivoStatusRuim(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(nil)); err == nil {
		t.Fatal("esperava erro")
	}
	if _, e := os.Stat(dest + ".parcial"); e == nil {
		t.Fatal(".parcial sobrou")
	}
}

// servidor falso de releases: versao -> corpo.
func servidorClaude(latest string, bins map[string][]byte) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			fmt.Fprint(w, latest)
			return
		}
		for v, b := range bins {
			if r.URL.Path == "/"+v+"/manifest.json" {
				fmt.Fprintf(w, `{"platforms":{"win32-x64":{"checksum":%q}}}`, sha(b))
				return
			}
			if r.URL.Path == "/"+v+"/win32-x64/claude.exe" {
				w.Write(b)
				return
			}
		}
		http.NotFound(w, r)
	}))
}

func TestClaudeGarantirBaixa(t *testing.T) {
	srv := servidorClaude("2.0.1\n", map[string][]byte{"2.0.1": []byte("exe201")})
	defer srv.Close()
	dir := t.TempDir()
	exe, v, err := Claude{Base: srv.URL, Cli: srv.Client()}.Garantir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if v != "2.0.1" || exe != filepath.Join(dir, "claude", "2.0.1", "claude.exe") {
		t.Fatalf("exe=%s v=%s", exe, v)
	}
	if b, _ := os.ReadFile(exe); string(b) != "exe201" {
		t.Fatal("conteudo")
	}
}

func TestClaudeLatestHTML(t *testing.T) {
	srv := servidorClaude("<html>portal</html>", nil)
	defer srv.Close()
	_, _, err := Claude{Base: srv.URL, Cli: srv.Client()}.Garantir(context.Background(), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "downloads.claude.ai") {
		t.Fatalf("err=%v", err)
	}
}

func criarLocal(t *testing.T, dir string, versoes ...string) {
	for _, v := range versoes {
		p := filepath.Join(dir, "claude", v)
		os.MkdirAll(p, 0o755)
		os.WriteFile(filepath.Join(p, "claude.exe"), []byte("x"+v), 0o755)
		os.WriteFile(filepath.Join(p, "claude.exe.sha256"), []byte(sha([]byte("x"+v))), 0o644)
	}
}

func TestClaudeSemRedeUsaLocal(t *testing.T) {
	srv := servidorClaude("", nil)
	url := srv.URL
	cli := srv.Client()
	srv.Close() // sem rede
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.9", "2.0.10")
	exe, v, err := Claude{Base: url, Cli: cli}.Garantir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if v != "2.0.10" || exe != filepath.Join(dir, "claude", "2.0.10", "claude.exe") {
		t.Fatalf("exe=%s v=%s", exe, v)
	}
}

func TestClaudeSemRedeSemLocalErro(t *testing.T) {
	srv := servidorClaude("", nil)
	url, cli := srv.URL, srv.Client()
	srv.Close()
	if _, _, err := (Claude{Base: url, Cli: cli}).Garantir(context.Background(), t.TempDir()); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestClaudeMantemDuasVersoes(t *testing.T) {
	srv := servidorClaude("2.0.11", map[string][]byte{"2.0.11": []byte("n")})
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.8", "2.0.9", "2.0.10")
	if _, _, err := (Claude{Base: srv.URL, Cli: srv.Client()}).Garantir(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(dir, "claude"))
	var nomes []string
	for _, e := range ents {
		nomes = append(nomes, e.Name())
	}
	if len(nomes) != 2 || nomes[0] != "2.0.10" || nomes[1] != "2.0.11" {
		t.Fatalf("restaram %v", nomes)
	}
}

func TestClaudeChecksumInvalido(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprint(w, "2.0.1")
		case "/2.0.1/manifest.json":
			fmt.Fprint(w, `{"platforms":{"win32-x64":{"checksum":"zz"}}}`)
		}
	}))
	defer srv.Close()
	if _, _, err := (Claude{Base: srv.URL, Cli: srv.Client()}).Garantir(context.Background(), t.TempDir()); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestFixosGit(t *testing.T) {
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(GitSHA256) {
		t.Fatal("sha")
	}
	if !strings.HasPrefix(GitURL, "https://github.com/") || GitVersao == "" {
		t.Fatal("url")
	}
}

func TestGitExtraiEDevolveBash(t *testing.T) {
	corpo := []byte("fake-7z-exe")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(corpo) }))
	defer srv.Close()
	dir := t.TempDir()
	chamadas := 0
	g := Gerenciador{Url: srv.URL, SHA256: sha(corpo), Extrair: func(ctx context.Context, arq, destino string) error {
		chamadas++
		if !strings.HasSuffix(arq, ".7z.exe") {
			t.Errorf("arq=%s", arq)
		}
		os.MkdirAll(filepath.Join(destino, "bin"), 0o755)
		return os.WriteFile(filepath.Join(destino, "bin", "bash.exe"), nil, 0o755)
	}}
	bash, err := g.Git(context.Background(), srv.Client(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if bash != filepath.Join(dir, "git", "bin", "bash.exe") {
		t.Fatal(bash)
	}
	// ja extraido: nao baixa nem extrai de novo.
	srv.Close()
	if _, err := g.Git(context.Background(), srv.Client(), dir); err != nil || chamadas != 1 {
		t.Fatalf("err=%v chamadas=%d", err, chamadas)
	}
	if GitCmdDir(dir) != filepath.Join(dir, "git", "cmd") {
		t.Fatal("cmd")
	}
}

func TestClaudeHashErradoComLocalAvisa(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprint(w, "2.0.5")
		case "/2.0.5/manifest.json":
			fmt.Fprintf(w, `{"platforms":{"win32-x64":{"checksum":%q}}}`, sha([]byte("bom")))
		default:
			w.Write([]byte("adulterado"))
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	exe, v, err := Claude{Base: srv.URL, Cli: srv.Client()}.Garantir(context.Background(), dir)
	if exe != filepath.Join(dir, "claude", "2.0.1", "claude.exe") || v != "2.0.1" {
		t.Fatalf("exe=%s v=%s", exe, v)
	}
	if !errors.Is(err, ErrAtualizacaoSuspeita) || !errors.Is(err, ErrHashDiferente) {
		t.Fatalf("err=%v", err)
	}
}

func TestClaudeLatestHTMLComLocalAvisa(t *testing.T) {
	srv := servidorClaude("<html>", nil)
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	_, _, err := Claude{Base: srv.URL, Cli: srv.Client()}.Garantir(context.Background(), dir)
	if !errors.Is(err, ErrAtualizacaoSuspeita) {
		t.Fatalf("err=%v", err)
	}
}

func TestClaudeServidorForaComLocalSemErro(t *testing.T) {
	srv := servidorClaude("", nil)
	url, cli := srv.URL, srv.Client()
	srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	if _, _, err := (Claude{Base: url, Cli: cli}).Garantir(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeLocalAdulteradoNaoDevolve(t *testing.T) {
	srv := servidorClaude("", nil)
	url, cli := srv.URL, srv.Client()
	srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1", "2.0.2")
	os.WriteFile(filepath.Join(dir, "claude", "2.0.2", "claude.exe"), []byte("evil"), 0o755)
	exe, v, err := Claude{Base: url, Cli: cli}.Garantir(context.Background(), dir)
	if err != nil || v != "2.0.1" {
		t.Fatalf("v=%s err=%v exe=%s", v, err, exe)
	}
	if _, e := os.Stat(filepath.Join(dir, "claude", "2.0.2")); e == nil {
		t.Fatal("versao adulterada nao foi apagada")
	}
	// unica versao adulterada: erro.
	os.WriteFile(filepath.Join(dir, "claude", "2.0.1", "claude.exe"), []byte("evil"), 0o755)
	if _, _, err := (Claude{Base: url, Cli: cli}).Garantir(context.Background(), dir); !errors.Is(err, ErrLocalCorrompido) {
		t.Fatalf("err=%v", err)
	}
}

func TestClaudeLocalAdulteradoBaixaDeNovo(t *testing.T) {
	srv := servidorClaude("2.0.1", map[string][]byte{"2.0.1": []byte("bom")})
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	os.WriteFile(filepath.Join(dir, "claude", "2.0.1", "claude.exe"), []byte("evil"), 0o755)
	exe, _, err := Claude{Base: srv.URL, Cli: srv.Client()}.Garantir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "bom" {
		t.Fatalf("conteudo %q", b)
	}
}

func TestGitReextraiQuandoVersaoMuda(t *testing.T) {
	corpo := []byte("fake")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(corpo) }))
	defer srv.Close()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "git", "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, "git", "bin", "bash.exe"), nil, 0o755)
	os.WriteFile(filepath.Join(dir, "git", "VERSAO"), []byte("1.0.0"), 0o644)
	n := 0
	g := Gerenciador{Url: srv.URL, SHA256: sha(corpo), Extrair: func(ctx context.Context, arq, destino string) error {
		n++
		os.MkdirAll(filepath.Join(destino, "bin"), 0o755)
		return os.WriteFile(filepath.Join(destino, "bin", "bash.exe"), nil, 0o755)
	}}
	if _, err := g.Git(context.Background(), srv.Client(), dir); err != nil || n != 1 {
		t.Fatalf("err=%v n=%d", err, n)
	}
	if m, _ := os.ReadFile(filepath.Join(dir, "git", "VERSAO")); string(m) != GitVersao {
		t.Fatalf("marcador %q", m)
	}
}
