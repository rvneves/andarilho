package baixar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// corpoGrande tem bytes diferentes por posição (um erro de emenda aparece).
func corpoGrande(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/251)
	}
	return b
}

// servidorRange serve corpo com suporte a Range (http.ServeContent) e
// guarda os cabeçalhos Range recebidos.
type servidorRange struct {
	*httptest.Server
	mu     sync.Mutex
	ranges []string
}

func novoServidorRange(corpo []byte) *servidorRange {
	s := &servidorRange{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.ranges = append(s.ranges, r.Header.Get("Range"))
		s.mu.Unlock()
		http.ServeContent(w, r, "a.bin", time.Time{}, bytes.NewReader(corpo))
	}))
	return s
}

func TestArquivoRetomaComRange(t *testing.T) { // Ruling R12
	corpo := corpoGrande(100_000)
	srv := novoServidorRange(corpo)
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	os.WriteFile(dest+".parcial", corpo[:40_000], 0o644)
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, corpo) {
		t.Fatal("conteudo diferente")
	}
	if len(srv.ranges) != 1 || srv.ranges[0] != "bytes=40000-" {
		t.Fatalf("ranges = %q", srv.ranges)
	}
}

func TestArquivoServidorIgnoraRange(t *testing.T) {
	corpo := corpoGrande(50_000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(corpo) }))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	os.WriteFile(dest+".parcial", []byte("lixo de outra tentativa"), 0o644)
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, corpo) {
		t.Fatal("conteudo diferente")
	}
}

func TestArquivoContentRangeErradoRecomeca(t *testing.T) {
	corpo := corpoGrande(50_000)
	var pedidos atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedidos.Add(1)
		if r.Header.Get("Range") != "" {
			// diz que é parcial, mas manda desde o começo
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(corpo)-1, len(corpo)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(corpo)
			return
		}
		w.Write(corpo)
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	os.WriteFile(dest+".parcial", corpo[:1000], 0o644)
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, corpo) {
		t.Fatal("conteudo diferente")
	}
	if pedidos.Load() != 2 {
		t.Fatalf("pedidos = %d, esperado 2 (tentou retomar, recomeçou)", pedidos.Load())
	}
}

func TestArquivoParcialEstragadoRecomeca(t *testing.T) {
	corpo := corpoGrande(60_000)
	srv := novoServidorRange(corpo)
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	ruim := append([]byte(nil), corpo[:30_000]...)
	ruim[10] ^= 0xff
	os.WriteFile(dest+".parcial", ruim, 0o644)
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, corpo) {
		t.Fatal("conteudo diferente")
	}
	if len(srv.ranges) != 2 || srv.ranges[1] != "" {
		t.Fatalf("ranges = %q (esperado retomar e depois baixar inteiro)", srv.ranges)
	}
}

// servidorQueTrava manda metade e para de mandar (sem fechar); com Range,
// serve normalmente.
func servidorQueTrava(corpo []byte, metade int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			http.ServeContent(w, r, "a.bin", time.Time{}, bytes.NewReader(corpo))
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(corpo)))
		w.Write(corpo[:metade])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
}

func comParada(t *testing.T, d time.Duration) {
	antes := tempoParada
	tempoParada = d
	t.Cleanup(func() { tempoParada = antes })
}

func TestArquivoParadaAbortaEGuardaParcial(t *testing.T) { // Ruling R12
	comParada(t, 300*time.Millisecond)
	corpo := corpoGrande(80_000)
	srv := servidorQueTrava(corpo, 30_000)
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	inicio := time.Now()
	err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo))
	if !errors.Is(err, ErrParado) {
		t.Fatalf("err = %v, esperado ErrParado", err)
	}
	if d := time.Since(inicio); d > 5*time.Second {
		t.Fatalf("demorou %v para desistir", d)
	}
	if fi, err := os.Stat(dest + ".parcial"); err != nil || fi.Size() != 30_000 {
		t.Fatalf("parcial: %v %v", fi, err)
	}
	// a próxima tentativa continua de onde parou
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, corpo) {
		t.Fatal("conteudo diferente")
	}
}

func TestArquivoLentoMasAndandoNaoAborta(t *testing.T) {
	comParada(t, 300*time.Millisecond)
	corpo := corpoGrande(10_000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i < len(corpo); i += 1000 { // ~1,2 s no total, bem mais que a parada
			w.Write(corpo[i : i+1000])
			w.(http.Flusher).Flush()
			time.Sleep(120 * time.Millisecond)
		}
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "a.bin")
	if err := Arquivo(context.Background(), srv.Client(), srv.URL, dest, sha(corpo)); err != nil {
		t.Fatal(err)
	}
}

// ---- Claude: verificação curta e pergunta antes de atualizar ----

func TestClaudePrepararRecusaUsaLocal(t *testing.T) { // Ruling R12
	var pediuExe atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprint(w, "2.0.2")
		case "/2.0.2/manifest.json":
			fmt.Fprintf(w, `{"platforms":{"win32-x64":{"checksum":%q}}}`, sha([]byte("novo")))
		default:
			pediuExe.Store(true)
			w.Write([]byte("novo"))
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	var perguntada string
	exe, v, err := Claude{Base: srv.URL, Cli: srv.Client()}.Preparar(context.Background(), dir,
		func(nova string) bool { perguntada = nova; return false })
	if err != nil || v != "2.0.1" || exe != filepath.Join(dir, "claude", "2.0.1", "claude.exe") {
		t.Fatalf("exe=%s v=%s err=%v", exe, v, err)
	}
	if perguntada != "2.0.2" || pediuExe.Load() {
		t.Fatalf("perguntada=%q baixou=%v", perguntada, pediuExe.Load())
	}
}

func TestClaudePrepararAceitaBaixa(t *testing.T) {
	srv := servidorClaude("2.0.2", map[string][]byte{"2.0.2": []byte("novo")})
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	exe, v, err := Claude{Base: srv.URL, Cli: srv.Client()}.Preparar(context.Background(), dir,
		func(string) bool { return true })
	if err != nil || v != "2.0.2" {
		t.Fatalf("v=%s err=%v", v, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "novo" {
		t.Fatalf("conteudo %q", b)
	}
}

func TestClaudePrepararSemLocalNaoPergunta(t *testing.T) {
	srv := servidorClaude("2.0.2", map[string][]byte{"2.0.2": []byte("novo")})
	defer srv.Close()
	_, v, err := Claude{Base: srv.URL, Cli: srv.Client()}.Preparar(context.Background(), t.TempDir(),
		func(string) bool { t.Error("perguntou sem versão local"); return false })
	if err != nil || v != "2.0.2" {
		t.Fatalf("v=%s err=%v", v, err)
	}
}

func TestClaudeMesmaVersaoNaoPergunta(t *testing.T) {
	srv := servidorClaude("2.0.1", nil)
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	_, v, err := Claude{Base: srv.URL, Cli: srv.Client()}.Preparar(context.Background(), dir,
		func(string) bool { t.Error("perguntou sem versão nova"); return false })
	if err != nil || v != "2.0.1" {
		t.Fatalf("v=%s err=%v", v, err)
	}
}

func TestClaudeVerificarTimeoutCurtoComLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select { // rede lenta demais para conferir
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	criarLocal(t, dir, "2.0.1")
	c := Claude{Base: srv.URL, Cli: srv.Client(), TimeoutVerificar: 200 * time.Millisecond}
	inicio := time.Now()
	local, nova, err := c.Verificar(context.Background(), dir)
	if local != "2.0.1" || nova != "" || err == nil {
		t.Fatalf("local=%q nova=%q err=%v", local, nova, err)
	}
	if d := time.Since(inicio); d > 3*time.Second {
		t.Fatalf("Verificar levou %v", d)
	}
	// e Preparar segue com a local, sem erro
	if _, v, err := c.Preparar(context.Background(), dir, nil); err != nil || v != "2.0.1" {
		t.Fatalf("v=%s err=%v", v, err)
	}
}

func TestClaudeDownloadParadoRetomaNaProxima(t *testing.T) {
	comParada(t, 300*time.Millisecond)
	corpo := corpoGrande(70_000)
	var travar atomic.Bool
	travar.Store(true)
	var ranges []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/latest":
			fmt.Fprint(w, "2.0.3")
		case r.URL.Path == "/2.0.3/manifest.json":
			fmt.Fprintf(w, `{"platforms":{"win32-x64":{"checksum":%q}}}`, sha(corpo))
		case strings.HasSuffix(r.URL.Path, "/claude.exe"):
			mu.Lock()
			ranges = append(ranges, r.Header.Get("Range"))
			mu.Unlock()
			if travar.Load() {
				w.Header().Set("Content-Length", fmt.Sprint(len(corpo)))
				w.Write(corpo[:20_000])
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			http.ServeContent(w, r, "claude.exe", time.Time{}, bytes.NewReader(corpo))
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := Claude{Base: srv.URL, Cli: srv.Client()}
	if _, _, err := c.Garantir(context.Background(), dir); !errors.Is(err, ErrParado) {
		t.Fatalf("err=%v", err)
	}
	travar.Store(false)
	exe, _, err := c.Garantir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); !bytes.Equal(b, corpo) {
		t.Fatal("conteudo diferente")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ranges) != 2 || ranges[1] != "bytes=20000-" {
		t.Fatalf("ranges = %q", ranges)
	}
}
