package cofre

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

var senhaTeste = []byte("correta cavalo bateria grampo")

// escreve cria os arquivos (caminho relativo -> conteúdo) dentro de base.
func escreve(t *testing.T, base string, arquivos map[string]string) {
	t.Helper()
	for nome, conteudo := range arquivos {
		p := filepath.Join(base, filepath.FromSlash(nome))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(conteudo), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// confere verifica que base contém exatamente os arquivos esperados.
func confere(t *testing.T, base string, esperado map[string]string) {
	t.Helper()
	achados := map[string]string{}
	err := filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		achados[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(achados) != len(esperado) {
		t.Fatalf("arquivos = %v, esperado %v", achados, esperado)
	}
	for k, v := range esperado {
		if achados[k] != v {
			t.Fatalf("%s = %q, esperado %q", k, achados[k], v)
		}
	}
}

func vazia(t *testing.T, pasta string) {
	t.Helper()
	ents, err := os.ReadDir(pasta)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		t.Fatalf("pasta %s deveria estar vazia, tem %d entradas", pasta, len(ents))
	}
}

// pequenosBlocos força vários blocos por arquivo para exercitar o formato.
func pequenosBlocos(t *testing.T) {
	t.Helper()
	antigo := tamBloco
	tamBloco = 64
	t.Cleanup(func() { tamBloco = antigo })
}

var amostra = map[string]string{
	"a.txt":               "alfa",
	"b.json":              `{"token":"segredo"}`,
	"sub/dir/c.txt":       string(bytes.Repeat([]byte("xyz"), 1000)),
	"sub/vazio-nao.txt":   "",
	"historico/log.jsonl": "linha1\nlinha2\n",
}

func TestFecharAbrirIdaVolta(t *testing.T) {
	for _, pequeno := range []bool{false, true} {
		t.Run(map[bool]string{false: "bloco-normal", true: "blocos-pequenos"}[pequeno], func(t *testing.T) {
			if pequeno {
				pequenosBlocos(t)
			}
			dir := t.TempDir()
			pasta := filepath.Join(dir, "perfil")
			arq := filepath.Join(dir, "perfil.cofre")
			escreve(t, pasta, amostra)
			if err := os.MkdirAll(filepath.Join(pasta, "pasta-vazia"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := Fechar(pasta, arq, senhaTeste); err != nil {
				t.Fatalf("Fechar: %v", err)
			}
			vazia(t, pasta)
			if err := Abrir(arq, pasta, senhaTeste); err != nil {
				t.Fatalf("Abrir: %v", err)
			}
			confere(t, pasta, amostra)
			if fi, err := os.Stat(filepath.Join(pasta, "pasta-vazia")); err != nil || !fi.IsDir() {
				t.Fatalf("pasta vazia não restaurada: %v", err)
			}
		})
	}
}

func TestFecharPastaVaziaIdaVolta(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	arq := filepath.Join(dir, "perfil.cofre")
	if err := os.Mkdir(pasta, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Fechar(pasta, arq, senhaTeste); err != nil {
		t.Fatal(err)
	}
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	vazia(t, pasta)
}

func fechado(t *testing.T) (pasta, arq string) {
	t.Helper()
	dir := t.TempDir()
	pasta = filepath.Join(dir, "perfil")
	arq = filepath.Join(dir, "perfil.cofre")
	escreve(t, pasta, amostra)
	if err := Fechar(pasta, arq, senhaTeste); err != nil {
		t.Fatal(err)
	}
	return pasta, arq
}

func TestSenhaErrada(t *testing.T) {
	pasta, arq := fechado(t)
	err := Abrir(arq, pasta, []byte("senha errada"))
	if !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("err = %v, esperado ErrSenhaErrada", err)
	}
	vazia(t, pasta)
	// A senha certa continua funcionando depois.
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, amostra)
}

func TestSenhaNaoEhZeradaNoChamador(t *testing.T) {
	pasta, arq := fechado(t)
	senha := append([]byte(nil), senhaTeste...)
	if err := Abrir(arq, pasta, senha); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(senha, senhaTeste) {
		t.Fatal("Abrir alterou a senha do chamador (Task 12 reusa a senha no Fechar)")
	}
}

func TestFecharApagaPasta(t *testing.T) {
	pasta, _ := fechado(t)
	if _, err := os.Stat(pasta); err != nil {
		t.Fatalf("a própria pasta deve continuar existindo: %v", err)
	}
	vazia(t, pasta)
	if aberta, err := PastaAberta(pasta); err != nil || aberta {
		t.Fatalf("PastaAberta = %v, %v; esperado false, nil após Fechar", aberta, err)
	}
}

// I-2: pasta vazia + cofre existente = provável Abrir que falhou; Fechar
// não pode trocar o perfil real por um vazio.
func TestFecharPastaVaziaComCofreExistente(t *testing.T) {
	pasta, arq := fechado(t)
	antigo, err := os.ReadFile(arq)
	if err != nil {
		t.Fatal(err)
	}
	if err := Fechar(pasta, arq, senhaTeste); !errors.Is(err, ErrPastaVazia) {
		t.Fatalf("err = %v, esperado ErrPastaVazia", err)
	}
	atual, _ := os.ReadFile(arq)
	if !bytes.Equal(antigo, atual) {
		t.Fatal("cofre existente foi alterado")
	}
	if _, err := os.Stat(arq + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("nada deveria ser gravado")
	}
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, amostra)
}

// I-1: renomear substitui o destino existente e falha sem estragar nada.
func TestRenomearSubstitui(t *testing.T) {
	dir := t.TempDir()
	de, para := filepath.Join(dir, "de"), filepath.Join(dir, "para")
	os.WriteFile(de, []byte("novo"), 0o600)
	os.WriteFile(para, []byte("velho"), 0o600)
	if err := renomear(de, para); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(para); string(b) != "novo" {
		t.Fatalf("para = %q", b)
	}
	if _, err := os.Stat(de); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("origem deveria sumir")
	}
	if err := renomear(filepath.Join(dir, "nada"), para); err == nil {
		t.Fatal("renomear de inexistente deveria falhar")
	}
}

// M-2: o cofre dentro da pasta por outro caminho (junção) também é recusado.
func TestFecharRecusaCofreDentroDaPastaPorJuncao(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	escreve(t, pasta, amostra)
	juncao := filepath.Join(dir, "atalho")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", juncao, pasta).CombinedOutput(); err != nil {
		t.Skipf("mklink /J indisponível: %v %s", err, out)
	}
	defer os.Remove(juncao)
	if err := Fechar(pasta, filepath.Join(juncao, "x.cofre"), senhaTeste); err == nil {
		t.Fatal("Fechar deveria recusar cofre dentro da pasta via junção")
	}
	confere(t, pasta, amostra)
}

func TestFecharSubstituiCofreAntigo(t *testing.T) {
	pasta, arq := fechado(t)
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	escreve(t, pasta, map[string]string{"novo.txt": "novo"})
	if err := Fechar(pasta, arq, senhaTeste); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(arq + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".tmp não deveria sobrar: %v", err)
	}
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	esperado := map[string]string{"novo.txt": "novo"}
	for k, v := range amostra {
		esperado[k] = v
	}
	confere(t, pasta, esperado)
}

func TestFecharFalhaPreservaTudo(t *testing.T) {
	pasta, arq := fechado(t)
	antigo, err := os.ReadFile(arq)
	if err != nil {
		t.Fatal(err)
	}
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	// Um diretório no lugar do .tmp impede a gravação.
	if err := os.Mkdir(arq+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(arq+".tmp", "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Fechar(pasta, arq, senhaTeste); err == nil {
		t.Fatal("Fechar deveria falhar")
	}
	confere(t, pasta, amostra)
	atual, err := os.ReadFile(arq)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(antigo, atual) {
		t.Fatal("cofre antigo foi alterado")
	}
}

func TestFecharDestinoInexistenteNaoApaga(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	escreve(t, pasta, amostra)
	arq := filepath.Join(dir, "nao", "existe", "perfil.cofre")
	if err := Fechar(pasta, arq, senhaTeste); err == nil {
		t.Fatal("Fechar deveria falhar")
	}
	confere(t, pasta, amostra)
}

func TestFecharRecusaCofreDentroDaPasta(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	escreve(t, pasta, amostra)
	if err := Fechar(pasta, filepath.Join(pasta, "x.cofre"), senhaTeste); err == nil {
		t.Fatal("Fechar deveria recusar cofre dentro da pasta")
	}
	confere(t, pasta, amostra)
}

func TestFecharPastaInexistente(t *testing.T) {
	dir := t.TempDir()
	arq := filepath.Join(dir, "perfil.cofre")
	if err := Fechar(filepath.Join(dir, "nada"), arq, senhaTeste); err == nil {
		t.Fatal("Fechar de pasta inexistente deveria falhar")
	}
	if _, err := os.Stat(arq); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("nenhum cofre deveria ser criado")
	}
}

func TestAbrirRecusaPastaNaoVazia(t *testing.T) {
	pasta, arq := fechado(t)
	escreve(t, pasta, map[string]string{"a.txt": "sessao que caiu"})
	if err := Abrir(arq, pasta, senhaTeste); !errors.Is(err, ErrPastaNaoVazia) {
		t.Fatalf("err = %v, esperado ErrPastaNaoVazia", err)
	}
	confere(t, pasta, map[string]string{"a.txt": "sessao que caiu"})
}

func TestAbrirCriaPastaInexistente(t *testing.T) {
	pasta, arq := fechado(t)
	if err := os.Remove(pasta); err != nil {
		t.Fatal(err)
	}
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, amostra)
}

func TestAbrirArquivoInexistente(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	err := Abrir(filepath.Join(dir, "nada.cofre"), pasta, senhaTeste)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, esperado ErrNotExist", err)
	}
	naoExiste(t, pasta)
}

func TestCabecalho(t *testing.T) {
	_, arq := fechado(t)
	b, err := os.ReadFile(arq)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("ANDC1")) {
		t.Fatalf("cabeçalho = %q", b[:5])
	}
	if len(b) < 5+16+12+16 {
		t.Fatalf("arquivo curto demais: %d", len(b))
	}
	// O conteúdo não aparece em claro.
	if bytes.Contains(b, []byte("segredo")) {
		t.Fatal("texto em claro dentro do cofre")
	}
}

func TestSalENonceAleatorios(t *testing.T) {
	_, arq1 := fechado(t)
	_, arq2 := fechado(t)
	a, _ := os.ReadFile(arq1)
	b, _ := os.ReadFile(arq2)
	if bytes.Equal(a[5:33], b[5:33]) {
		t.Fatal("sal+nonce repetidos entre dois cofres")
	}
}

func TestFormatoInvalido(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	for nome, conteudo := range map[string][]byte{
		"vazio":      {},
		"magica":     append([]byte("XXXX1"), make([]byte, 100)...),
		"so-cabecal": append([]byte("ANDC1"), make([]byte, 10)...),
	} {
		arq := filepath.Join(dir, nome)
		if err := os.WriteFile(arq, conteudo, 0o600); err != nil {
			t.Fatal(err)
		}
		err := Abrir(arq, pasta, senhaTeste)
		if !errors.Is(err, ErrFormato) {
			t.Fatalf("%s: err = %v, esperado ErrFormato", nome, err)
		}
		naoExiste(t, pasta)
	}
}

// altera aplica f aos bytes do cofre e devolve o erro de Abrir.
func altera(t *testing.T, f func([]byte) []byte) (error, string) {
	t.Helper()
	pasta, arq := fechado(t)
	b, err := os.ReadFile(arq)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(arq, f(b), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(pasta); err != nil {
		t.Fatal(err)
	}
	return Abrir(arq, pasta, senhaTeste), pasta
}

func TestCorrompido(t *testing.T) {
	pequenosBlocos(t)
	casos := map[string]struct {
		f        func([]byte) []byte
		esperado error
	}{
		// Sal, nonce ou o primeiro bloco alterados são indistinguíveis de
		// senha errada no GCM.
		"sal":            {func(b []byte) []byte { b[6] ^= 1; return b }, ErrSenhaErrada},
		"primeiro-bloco": {func(b []byte) []byte { b[40] ^= 1; return b }, ErrSenhaErrada},
		// Depois que o primeiro bloco autenticou, a senha está certa.
		"bloco-do-meio":    {func(b []byte) []byte { b[len(b)/2] ^= 1; return b }, ErrCorrompido},
		"ultimo-byte":      {func(b []byte) []byte { b[len(b)-1] ^= 1; return b }, ErrCorrompido},
		"truncado-no-meio": {func(b []byte) []byte { return b[:len(b)-10] }, ErrCorrompido},
		// Remove o último bloco inteiro: o penúltimo não está marcado como final.
		"sem-ultimo-bloco": {func(b []byte) []byte {
			corpo := len(b) - tamCabecalho
			n := tamBloco + tagSize
			resto := corpo % n
			if resto == 0 {
				resto = n
			}
			return b[:len(b)-resto]
		}, ErrCorrompido},
		"bytes-extras": {func(b []byte) []byte { return append(b, 0) }, ErrCorrompido},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			err, pasta := altera(t, c.f)
			if !errors.Is(err, c.esperado) {
				t.Fatalf("err = %v, esperado %v", err, c.esperado)
			}
			naoExiste(t, pasta)
		})
	}
}

// cofreAMao cifra um tar construído no teste.
func cofreAMao(t *testing.T, entradas func(tw *tar.Writer)) string {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	entradas(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	arq := filepath.Join(t.TempDir(), "mao.cofre")
	f, err := os.Create(arq)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := cifrar(f, bytes.NewReader(buf.Bytes()), senhaTeste); err != nil {
		t.Fatal(err)
	}
	return arq
}

func arquivoTar(tw *tar.Writer, nome, conteudo string) {
	tw.WriteHeader(&tar.Header{Name: nome, Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(conteudo))})
	tw.Write([]byte(conteudo))
}

func TestCofreAMaoValido(t *testing.T) {
	arq := cofreAMao(t, func(tw *tar.Writer) { arquivoTar(tw, "ok/a.txt", "a") })
	pasta := filepath.Join(t.TempDir(), "p")
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, map[string]string{"ok/a.txt": "a"})
}

func TestAbrirRejeitaCaminhoMalicioso(t *testing.T) {
	casos := map[string]func(tw *tar.Writer){
		"ponto-ponto":      func(tw *tar.Writer) { arquivoTar(tw, "../x", "mal") },
		"ponto-ponto-meio": func(tw *tar.Writer) { arquivoTar(tw, "a/../../x", "mal") },
		"contrabarra":      func(tw *tar.Writer) { arquivoTar(tw, `..\x`, "mal") },
		"absoluto":         func(tw *tar.Writer) { arquivoTar(tw, "/x", "mal") },
		"absoluto-contra":  func(tw *tar.Writer) { arquivoTar(tw, `\x`, "mal") },
		"letra-unidade":    func(tw *tar.Writer) { arquivoTar(tw, "C:/x", "mal") },
		"letra-relativa":   func(tw *tar.Writer) { arquivoTar(tw, "C:x", "mal") },
		"unc":              func(tw *tar.Writer) { arquivoTar(tw, `\\srv\share\x`, "mal") },
		"vazio":            func(tw *tar.Writer) { arquivoTar(tw, "", "mal") },
		// Entrada boa antes da ruim: nada deve ser criado mesmo assim.
		"boa-depois-ruim": func(tw *tar.Writer) {
			arquivoTar(tw, "bom.txt", "bom")
			arquivoTar(tw, "../x", "mal")
		},
		"symlink": func(tw *tar.Writer) {
			tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "../x"})
		},
		"hardlink": func(tw *tar.Writer) {
			arquivoTar(tw, "a", "a")
			tw.WriteHeader(&tar.Header{Name: "b", Typeflag: tar.TypeLink, Linkname: "a"})
		},
		"dispositivo": func(tw *tar.Writer) {
			tw.WriteHeader(&tar.Header{Name: "dev", Typeflag: tar.TypeChar})
		},
		"duplicado": func(tw *tar.Writer) {
			arquivoTar(tw, "a", "1")
			arquivoTar(tw, "a", "2")
		},
		"duplicado-maiusculas": func(tw *tar.Writer) {
			arquivoTar(tw, "a.txt", "1")
			arquivoTar(tw, "A.TXT", "2")
		},
		// M-3: o Windows descarta ponto e espaço finais ("a." vira "a").
		"ponto-final":   func(tw *tar.Writer) { arquivoTar(tw, "a.", "mal") },
		"espaco-final":  func(tw *tar.Writer) { arquivoTar(tw, "a ", "mal") },
		"pasta-ponto":   func(tw *tar.Writer) { arquivoTar(tw, "d./a", "mal") },
		"pasta-espaco":  func(tw *tar.Writer) { arquivoTar(tw, "d /a", "mal") },
		"reservado-con": func(tw *tar.Writer) { arquivoTar(tw, "sub/CON", "mal") },
		"pai-arquivo":   func(tw *tar.Writer) { arquivoTar(tw, "a", "1"); arquivoTar(tw, "a/b", "2") },
		// M-3: "a" já é pasta implícita por causa de "a/b".
		"arquivo-sobre-pasta-implicita": func(tw *tar.Writer) {
			arquivoTar(tw, "a/b", "1")
			arquivoTar(tw, "a", "2")
		},
	}
	for nome, entradas := range casos {
		t.Run(nome, func(t *testing.T) {
			arq := cofreAMao(t, entradas)
			base := t.TempDir()
			pasta := filepath.Join(base, "dest", "perfil")
			err := Abrir(arq, pasta, senhaTeste)
			if err == nil {
				t.Fatal("esperado erro")
			}
			if errors.Is(err, ErrSenhaErrada) {
				t.Fatalf("erro errado: %v", err)
			}
			naoExiste(t, pasta)
			for _, fora := range []string{filepath.Join(base, "dest", "x"), filepath.Join(base, "x")} {
				if _, err := os.Stat(fora); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("criado fora da pasta: %s", fora)
				}
			}
		})
	}
}

func TestPastaAberta(t *testing.T) {
	dir := t.TempDir()
	quer := func(p string, esperado bool) {
		t.Helper()
		aberta, err := PastaAberta(p)
		if err != nil || aberta != esperado {
			t.Fatalf("PastaAberta(%s) = %v, %v; esperado %v, nil", p, aberta, err, esperado)
		}
	}
	quer(filepath.Join(dir, "nada"), false)
	p := filepath.Join(dir, "p")
	os.Mkdir(p, 0o700)
	quer(p, false)
	escreve(t, p, map[string]string{"x": "1"})
	quer(p, true)
	// Um arquivo no lugar da pasta é erro, não "fechada".
	if _, err := PastaAberta(filepath.Join(p, "x")); err == nil {
		t.Fatal("PastaAberta de um arquivo deveria dar erro")
	}
}

// Tar à mão com pasta explícita depois da implícita é válido.
func TestCofreAMaoPastaDepoisDoConteudo(t *testing.T) {
	arq := cofreAMao(t, func(tw *tar.Writer) {
		arquivoTar(tw, "a/b", "1")
		tw.WriteHeader(&tar.Header{Name: "a/", Typeflag: tar.TypeDir, Mode: 0o700})
	})
	pasta := filepath.Join(t.TempDir(), "p")
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, map[string]string{"a/b": "1"})
}

// naoExiste: falhas de Abrir não podem nem criar a pasta de destino.
func naoExiste(t *testing.T, pasta string) {
	t.Helper()
	if _, err := os.Stat(pasta); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pasta %s não deveria existir (err=%v)", pasta, err)
	}
}

func TestFecharRenameFalhaPreservaPasta(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	escreve(t, pasta, amostra)
	// Um diretório não vazio no lugar do cofre: o .tmp é gravado, mas o
	// rename falha.
	arq := filepath.Join(dir, "perfil.cofre")
	escreve(t, arq, map[string]string{"ocupado": "x"})
	if err := Fechar(pasta, arq, senhaTeste); err == nil {
		t.Fatal("Fechar deveria falhar")
	}
	confere(t, pasta, amostra)
	if _, err := os.Stat(arq + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".tmp não deveria sobrar: %v", err)
	}
}

func TestCorrompidoDepoisDoFimDoTar(t *testing.T) {
	pequenosBlocos(t)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	arquivoTar(tw, "a.txt", "a")
	tw.Close()
	buf.Write(make([]byte, 1000)) // preenchimento depois do fim do tar
	arq := filepath.Join(t.TempDir(), "c.cofre")
	f, err := os.Create(arq)
	if err != nil {
		t.Fatal(err)
	}
	if err := cifrar(f, &buf, senhaTeste); err != nil {
		t.Fatal(err)
	}
	f.Close()
	b, _ := os.ReadFile(arq)
	b[len(b)-1] ^= 1
	os.WriteFile(arq, b, 0o600)
	pasta := filepath.Join(t.TempDir(), "p")
	if err := Abrir(arq, pasta, senhaTeste); !errors.Is(err, ErrCorrompido) {
		t.Fatalf("err = %v, esperado ErrCorrompido", err)
	}
	naoExiste(t, pasta)
}

func TestConferirSenha(t *testing.T) {
	_, arq := fechado(t)
	if err := ConferirSenha(arq, senhaTeste); err != nil {
		t.Fatalf("senha certa: %v", err)
	}
	if err := ConferirSenha(arq, []byte("outra")); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("senha errada: err = %v", err)
	}
	lixo := filepath.Join(t.TempDir(), "lixo.cofre")
	os.WriteFile(lixo, []byte("nada a ver"), 0o600)
	if err := ConferirSenha(lixo, senhaTeste); !errors.Is(err, ErrFormato) {
		t.Fatalf("formato: err = %v", err)
	}
}

func TestAbrirUsaPastaTemporaria(t *testing.T) {
	pasta, arq := fechado(t)
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, amostra)
	if _, err := os.Stat(pasta + sufixoAbrindo); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("sobrou %s: %v", sufixoAbrindo, err)
	}
}

func TestAbrirComRestosDeAbrindo(t *testing.T) {
	pasta, arq := fechado(t)
	escreve(t, pasta+sufixoAbrindo, map[string]string{"parcial": "x"})
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, amostra)
	if _, err := os.Stat(pasta + sufixoAbrindo); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("restos de .abrindo ficaram")
	}
}

func TestAbrirFalhaNaTrocaNaoDeixaPerfilParcial(t *testing.T) {
	pasta, arq := fechado(t)
	orig := renomearPasta
	defer func() { renomearPasta = orig }()
	renomearPasta = func(a, b string) error { return errors.New("em uso") }
	if err := Abrir(arq, pasta, senhaTeste); err == nil {
		t.Fatal("Abrir devia falhar")
	}
	vazia(t, pasta)
	if _, err := os.Stat(pasta + sufixoAbrindo); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("restos de .abrindo ficaram")
	}
}

func TestFecharLimpezaIncompleta(t *testing.T) {
	dir := t.TempDir()
	pasta, arq := filepath.Join(dir, "perfil"), filepath.Join(dir, "perfil.cofre")
	escreve(t, pasta, amostra)
	orig := apagarArvore
	defer func() { apagarArvore = orig }()
	apagarArvore = func(p string) error {
		// zera um arquivo e "trava" no meio, como um antivírus segurando
		filepath.WalkDir(p, func(q string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				os.WriteFile(q, make([]byte, 3), 0o600)
				return filepath.SkipAll
			}
			return nil
		})
		return errors.New("arquivo em uso")
	}
	err := Fechar(pasta, arq, senhaTeste)
	if !errors.Is(err, ErrLimpezaIncompleta) {
		t.Fatalf("err = %v", err)
	}
	vazia(t, pasta) // restos ficam fora da pasta do perfil
	if len(lixeiras(t, pasta)) != 1 {
		t.Fatal("restos deviam estar numa lixeira .apagando-*")
	}
	apagarArvore = orig
	if err := Recuperar(pasta); err != nil {
		t.Fatal(err)
	}
	if len(lixeiras(t, pasta)) != 0 {
		t.Fatal("Recuperar não apagou os restos")
	}
	if err := Abrir(arq, pasta, senhaTeste); err != nil {
		t.Fatal(err)
	}
	confere(t, pasta, amostra)
}

func TestFecharSemConseguirMoverMantemPastaInteira(t *testing.T) {
	esperasCurtas(t)
	dir := t.TempDir()
	pasta, arq := filepath.Join(dir, "perfil"), filepath.Join(dir, "perfil.cofre")
	escreve(t, pasta, amostra)
	orig := renomearPasta
	defer func() { renomearPasta = orig }()
	n := 0
	renomearPasta = func(a, b string) error { n++; return errors.New("pasta em uso") }
	err := Fechar(pasta, arq, senhaTeste)
	if !errors.Is(err, ErrLimpezaIncompleta) || !errors.Is(err, ErrPastaAindaAberta) {
		t.Fatalf("err = %v", err)
	}
	if n < 2 {
		t.Fatalf("rename tentado %d vez(es); devia insistir", n)
	}
	if cerr := ConferirSenha(arq, senhaTeste); cerr != nil {
		t.Fatalf("cofre não ficou guardado: %v", cerr)
	}
	// nada foi zerado: a pasta continua completa (selar de novo é seguro)
	confere(t, pasta, amostra)
}

func TestRecuperarApagaRestos(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	escreve(t, pasta+sufixoAbrindo, map[string]string{"a": "parcial"})
	escreve(t, pasta+sufixoApagando, map[string]string{"b": "\x00\x00"})
	escreve(t, pasta, map[string]string{"c": "fica"})
	if err := Recuperar(pasta); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{sufixoAbrindo, sufixoApagando, sufixoApagando + "-1"} {
		if _, err := os.Stat(pasta + s); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s sobrou", s)
		}
	}
	confere(t, pasta, map[string]string{"c": "fica"})
	if err := Recuperar(filepath.Join(dir, "nada")); err != nil {
		t.Fatalf("sem restos: %v", err)
	}
}

func TestApagar(t *testing.T) {
	dir := t.TempDir()
	escreve(t, filepath.Join(dir, "x"), map[string]string{"a/b": "1", "c": "2"})
	if err := Apagar(filepath.Join(dir, "x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("não apagou")
	}
	if err := Apagar(filepath.Join(dir, "x")); err != nil {
		t.Fatalf("inexistente: %v", err)
	}
}

// lixeiras lista as pastas <pasta>.apagando* irmãs de pasta.
func lixeiras(t *testing.T, pasta string) []string {
	t.Helper()
	m, err := filepath.Glob(pasta + sufixoApagando + "*")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func esperasCurtas(t *testing.T) {
	orig := esperasRenomear
	esperasRenomear = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { esperasRenomear = orig })
}

func TestFecharRenomeiaDepoisDeFalhasPassageiras(t *testing.T) {
	esperasCurtas(t)
	dir := t.TempDir()
	pasta, arq := filepath.Join(dir, "perfil"), filepath.Join(dir, "perfil.cofre")
	escreve(t, pasta, amostra)
	orig := renomearPasta
	defer func() { renomearPasta = orig }()
	n := 0
	renomearPasta = func(a, b string) error {
		n++
		if n < 3 {
			return errors.New("em uso por um instante")
		}
		return orig(a, b)
	}
	if err := Fechar(pasta, arq, senhaTeste); err != nil {
		t.Fatalf("err = %v", err)
	}
	vazia(t, pasta)
	if len(lixeiras(t, pasta)) != 0 {
		t.Fatal("sobrou lixeira")
	}
}

func TestFecharComLixeiraAntigaPresa(t *testing.T) {
	dir := t.TempDir()
	pasta, arq := filepath.Join(dir, "perfil"), filepath.Join(dir, "perfil.cofre")
	velha := pasta + sufixoApagando // nome fixo da rodada 1
	escreve(t, velha, map[string]string{"preso": "x"})
	f, err := os.Open(filepath.Join(velha, "preso")) // sem FILE_SHARE_DELETE
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	escreve(t, pasta, amostra)
	if err := Fechar(pasta, arq, senhaTeste); err != nil {
		t.Fatalf("lixeira antiga presa bloqueou o Fechar: %v", err)
	}
	vazia(t, pasta)
	if _, err := os.Stat(velha); err != nil {
		t.Fatal("Fechar não devia mexer na lixeira antiga")
	}
}

func TestRecuperarSoMexeNosRestos(t *testing.T) {
	dir := t.TempDir()
	pasta := filepath.Join(dir, "perfil")
	intocados := map[string]string{
		"perfil.cofre":      "c",
		"perfil.cofre.tmp":  "t",
		"perfilx.apagando":  "x",
		"perfilx.abrindo":   "y",
		"perfil.abrindo.ok": "z",
	}
	escreve(t, dir, intocados)
	escreve(t, pasta+sufixoApagando+"-9", map[string]string{"r": "r"})
	escreve(t, pasta+sufixoAbrindo, map[string]string{"r": "r"})
	if err := Recuperar(pasta); err != nil {
		t.Fatal(err)
	}
	for nome, conteudo := range intocados {
		if b, err := os.ReadFile(filepath.Join(dir, nome)); err != nil || string(b) != conteudo {
			t.Fatalf("%s foi mexido: %q %v", nome, b, err)
		}
	}
	if len(lixeiras(t, pasta)) != 0 {
		t.Fatal("lixeira ficou")
	}
	if _, err := os.Stat(pasta + sufixoAbrindo); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(".abrindo ficou")
	}
}
