package exportar

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func criar(t *testing.T, caminho, conteudo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caminho, []byte(conteudo), 0o644); err != nil {
		t.Fatal(err)
	}
}

func itensTeste(t *testing.T) (dir string, itens []Item) {
	dir = t.TempDir()
	criar(t, filepath.Join(dir, "a.exe"), "exe-bytes")
	criar(t, filepath.Join(dir, "sub", "b.txt"), "hello")
	return dir, []Item{
		{Origem: filepath.Join(dir, "a.exe"), Destino: "andarilho.exe"},
		{Origem: filepath.Join(dir, "sub", "b.txt"), Destino: "Andarilho-dados/b.txt"},
	}
}

func TestCopiar(t *testing.T) {
	_, itens := itensTeste(t)
	destino := t.TempDir()
	var ultimo, total int64
	if err := Copiar(destino, itens, func(feitos, tot int64) { ultimo, total = feitos, tot }); err != nil {
		t.Fatal(err)
	}
	// conteúdo copiado
	if b, _ := os.ReadFile(filepath.Join(destino, "andarilho.exe")); string(b) != "exe-bytes" {
		t.Fatalf("andarilho.exe = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(destino, "Andarilho-dados", "b.txt")); string(b) != "hello" {
		t.Fatalf("b.txt = %q", b)
	}
	// progresso terminou em total
	if total == 0 || ultimo != total {
		t.Fatalf("progresso feitos=%d total=%d", ultimo, total)
	}
}

func TestZipar(t *testing.T) {
	_, itens := itensTeste(t)
	destino := filepath.Join(t.TempDir(), "pacote.zip")
	var ultimo, total int64
	if err := Zipar(destino, itens, func(feitos, tot int64) { ultimo, total = feitos, tot }); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(destino)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	nomes := map[string]bool{}
	for _, f := range r.File {
		nomes[f.Name] = true
	}
	if !nomes["andarilho.exe"] || !nomes["Andarilho-dados/b.txt"] {
		t.Fatalf("zip sem as entradas: %v", nomes)
	}
	if total == 0 || ultimo != total {
		t.Fatalf("progresso feitos=%d total=%d", ultimo, total)
	}
}

func TestItensDePasta(t *testing.T) {
	dir := t.TempDir()
	criar(t, filepath.Join(dir, "x.txt"), "1")
	criar(t, filepath.Join(dir, "sub", "y.txt"), "2")
	itens, err := ItensDePasta(dir, "Andarilho-dados/programas")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, it := range itens {
		got[it.Destino] = true
	}
	if !got["Andarilho-dados/programas/x.txt"] || !got["Andarilho-dados/programas/sub/y.txt"] {
		t.Fatalf("destinos: %v", got)
	}
}
