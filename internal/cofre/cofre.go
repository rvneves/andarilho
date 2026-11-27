// Package cofre guarda a pasta do perfil (login do Claude, histórico,
// segredos do túnel) num único arquivo cifrado com senha.
//
// # Formato do arquivo .cofre (versão 1)
//
//	"ANDC1" (5 B) | sal (16 B) | nonce base (12 B) | bloco 0 | bloco 1 | ...
//
// A chave é Argon2id(senha, sal, time=3, memory=64 MiB, threads=4, 32 B) e
// a cifra é AES-256-GCM. O texto claro é um tar da pasta, dividido em blocos
// de tamBloco (1 MiB) bytes; cada bloco é selado separadamente:
//
//	nonce_i = nonce base XOR i (uint64 big-endian nos 8 últimos bytes)
//	AAD_i   = cabeçalho (33 B) | i (uint64 big-endian) | final (1 B: 1 ou 0)
//	bloco_i = AES-GCM(chave, nonce_i, texto_i, AAD_i)  (texto_i + 16 B de tag)
//
// Todos os blocos menos o último têm exatamente tamBloco bytes de texto
// claro; o último tem de 0 a tamBloco e é o único marcado como final. Há
// sempre pelo menos um bloco. O índice e a marca de final na AAD impedem
// reordenar, repetir, remover ou truncar blocos sem detecção.
//
// Por que blocos: perfis do Claude Code chegam a centenas de MB e o GCM só
// autentica a mensagem inteira no final. Com blocos, Fechar e Abrir
// trabalham em fluxo, com memória constante (~2 MiB), sem limite de tamanho
// e sem gravar texto claro temporário.
//
// # Garantias
//
//   - Fechar só apaga a pasta depois que o novo .cofre foi gravado,
//     sincronizado (Sync), relido e verificado com a chave, e renomeado
//     para o lugar. Qualquer falha antes disso deixa a pasta e o cofre
//     antigo intactos. Para apagar, a pasta primeiro é renomeada (com
//     algumas tentativas) para
//     pasta+".apagando-<n>" e recriada vazia; uma limpeza interrompida deixa os
//     restos lá (ErrLimpezaIncompleta), nunca na pasta do perfil. Se a
//     pasta não sai do lugar, fica inteira, sem nada zerado
//     (ErrLimpezaIncompleta + ErrPastaAindaAberta).
//   - Abrir extrai em pasta+".abrindo" e só renomeia para pasta no fim:
//     uma queda no meio não deixa um perfil parcial. Recuperar apaga esses
//     restos; eles nunca são selados num cofre.
//   - Abrir verifica o arquivo inteiro (todas as tags GCM e todos os nomes
//     do tar) antes de criar qualquer coisa no destino; numa falha
//     posterior (arquivo trocado entre as duas leituras) apaga o que já
//     tinha extraído. Abrir recusa pasta de destino não vazia.
//   - Só arquivos regulares e diretórios entram e saem do tar; nomes com
//     "..", caminho absoluto, letra de unidade, contrabarra ou nome
//     reservado do Windows são rejeitados.
//
// Senha errada e corrupção: o GCM não distingue as duas. Se o cabeçalho ou
// o primeiro bloco não autenticam, o erro é ErrSenhaErrada (que portanto
// também cobre corrupção nesse trecho). Se o primeiro bloco autentica, a
// senha está certa e qualquer falha posterior é ErrCorrompido.
package cofre

import (
	"archive/tar"
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

var (
	// ErrSenhaErrada: a senha não abre o cofre. Também cobre corrupção do
	// sal, do nonce ou do primeiro bloco, indistinguível no GCM.
	ErrSenhaErrada = errors.New("cofre: senha errada (ou início do arquivo corrompido)")
	// ErrCorrompido: a senha está certa, mas o arquivo foi alterado ou truncado.
	ErrCorrompido = errors.New("cofre: arquivo corrompido ou truncado")
	// ErrFormato: o arquivo não é um cofre ANDC1.
	ErrFormato = errors.New("cofre: formato desconhecido")
	// ErrPastaNaoVazia: Abrir não sobrescreve uma pasta com conteúdo
	// (provável sessão anterior que caiu).
	ErrPastaNaoVazia = errors.New("cofre: pasta de destino não está vazia")
	// ErrPastaVazia: Fechar recusou trocar um cofre existente por uma pasta
	// vazia (provável Abrir que falhou nesta sessão). Nada foi gravado.
	ErrPastaVazia = errors.New("cofre: pasta vazia; o cofre existente não foi substituído")
	// ErrConteudoInvalido: o tar tem entrada proibida (caminho fora da
	// pasta, link, dispositivo, duplicada...).
	ErrConteudoInvalido = errors.New("cofre: conteúdo inválido")
	// ErrLimpezaIncompleta: Fechar gravou e conferiu o cofre novo (os dados
	// estão guardados), mas não terminou de apagar a pasta. Os restos ficam
	// em pasta+".apagando" (Recuperar apaga) ou, se nem deu para movê-la, a
	// pasta continua inteira.
	ErrLimpezaIncompleta = errors.New("cofre: cofre guardado, mas a limpeza da pasta não terminou")
	// ErrPastaAindaAberta vem junto com ErrLimpezaIncompleta quando a pasta
	// nem pôde sair do lugar (algum programa segura um arquivo): os dados
	// estão no cofre, mas a pasta continua inteira, em claro, sem nada
	// zerado. Rodar de novo (Fechar) termina a limpeza.
	ErrPastaAindaAberta = errors.New("cofre: a pasta do perfil continua com os arquivos (algum programa os está usando)")
)

const (
	magica       = "ANDC1"
	tamSal       = 16
	tamNonce     = 12
	tamCabecalho = len(magica) + tamSal + tamNonce
	tagSize      = 16

	argonTime    = 3
	argonMemoria = 64 * 1024 // KiB
	argonThreads = 4
	tamChave     = 32
)

// tamBloco é o tamanho do bloco de texto claro. Faz parte do formato: só é
// variável para os testes exercitarem muitos blocos com pouco dado.
var tamBloco = 1 << 20

// PastaAberta diz se a pasta existe e tem alguma entrada (arquivo ou
// subpasta), ou seja, se há uma sessão aberta ou que caiu sem fechar.
// Pasta inexistente é (false, nil). Erro (sem permissão, um arquivo no
// lugar da pasta...) volta como erro: quem chama não deve tratá-lo como
// "fechada", pois Abrir também vai recusar.
func PastaAberta(pasta string) (bool, error) {
	d, err := os.Open(pasta)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer d.Close()
	nomes, err := d.Readdirnames(1)
	if err == io.EOF {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return len(nomes) > 0, nil
}

// Fechar empacota pasta, cifra com senha e grava em arquivo (via
// arquivo+".tmp" e rename); só então apaga o conteúdo da pasta (a pasta
// em si continua existindo, vazia). A senha não é alterada: pertence ao
// chamador, que deve zerá-la quando não precisar mais.
//
// O chamador precisa garantir que nenhum processo (o Claude Code, por
// exemplo) esteja escrevendo em pasta durante Fechar: o que for escrito
// depois de empacotado é apagado sem entrar no cofre.
//
// Se pasta está vazia e arquivo já existe, Fechar devolve ErrPastaVazia
// sem gravar nada: é o sinal de um Abrir que falhou, e fechar trocaria o
// perfil verdadeiro por um vazio. Pasta vazia sem cofre anterior (primeiro
// uso) é permitido.
func Fechar(pasta, arquivo string, senha []byte) error {
	absPasta, err := filepath.Abs(pasta)
	if err != nil {
		return err
	}
	absArq, err := filepath.Abs(arquivo)
	if err != nil {
		return err
	}
	fi, err := os.Stat(absPasta)
	if err != nil {
		return fmt.Errorf("cofre: pasta do perfil: %w", err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("cofre: %s não é uma pasta", pasta)
	}
	if dentro(absPasta, absArq) || dentroFisico(fi, absArq) {
		return fmt.Errorf("cofre: o arquivo %s não pode ficar dentro da pasta %s", arquivo, pasta)
	}
	tem, err := PastaAberta(absPasta)
	if err != nil {
		return fmt.Errorf("cofre: pasta do perfil: %w", err)
	}
	if !tem {
		if _, err := os.Lstat(absArq); err == nil {
			return ErrPastaVazia
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cofre: %w", err)
		}
	}

	cab, err := novoCabecalho()
	if err != nil {
		return err
	}
	chave := derivar(senha, cab)
	defer clear(chave)

	tmp := absArq + ".tmp"
	if err := gravarTmp(tmp, absPasta, cab, chave); err != nil {
		os.Remove(tmp) // falha ao remover um diretório no lugar é inofensiva
		return err
	}
	// Relê o que foi gravado antes de confiar nele: no pendrive, Sync bem
	// sucedido não garante leitura boa.
	if err := verificarArquivo(tmp, chave); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("cofre: verificação do cofre gravado falhou: %w", err)
	}
	tmpInfo, err := os.Stat(tmp)
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := renomear(tmp, absArq); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("cofre: substituir %s: %w", arquivo, err)
	}
	// Confere que o que está no lugar final é mesmo o cofre novo.
	if fi, err := os.Stat(absArq); err != nil || fi.Size() != tmpInfo.Size() {
		return fmt.Errorf("cofre: %s não confere depois da troca (pasta mantida): %v", arquivo, err)
	}
	// O cofre novo está no lugar; agora é seguro apagar a pasta. Primeiro
	// ela sai do lugar (rename, instantâneo) e só então é zerada: se a
	// limpeza parar no meio (antivírus, queda), os restos ficam em
	// pasta+".apagando", que nunca é selado, e a pasta do perfil fica vazia.
	// Se nem o rename for possível, a pasta fica inteira e intacta (selar de
	// novo depois é seguro, pois nada foi zerado).
	// Nome único: uma lixeira antiga presa (antivírus) nunca bloqueia esta.
	lixo := absPasta + sufixoApagando + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := renomearComInsistencia(absPasta, lixo); err != nil {
		// Pasta inteira e intacta (nada zerado): os dados em claro são
		// iguais ao cofre, e quem chama precisa avisar com força.
		return fmt.Errorf("%w: %w: %v", ErrLimpezaIncompleta, ErrPastaAindaAberta, err)
	}
	if err := os.MkdirAll(absPasta, 0o700); err != nil {
		return fmt.Errorf("%w: recriar a pasta do perfil: %v", ErrLimpezaIncompleta, err)
	}
	if err := apagarArvore(lixo); err != nil {
		return fmt.Errorf("%w: %v", ErrLimpezaIncompleta, err)
	}
	return nil
}

const (
	// sufixoAbrindo: Abrir extrai aqui e só renomeia para a pasta no fim.
	sufixoAbrindo = ".abrindo"
	// sufixoApagando: Fechar move a pasta para <pasta>.apagando-<n> antes de zerá-la.
	sufixoApagando = ".apagando"
)

// Pontos de troca para os testes simularem falhas.
var (
	apagarArvore  = apagar
	renomearPasta = os.Rename
)

func apagarSeExiste(p string) error {
	if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return apagarArvore(p)
}

// Recuperar apaga (com zeros) os restos de um Abrir ou Fechar
// interrompido: pasta+".abrindo" (extração incompleta) e pasta+".apagando"
// (limpeza incompleta). Esses restos nunca são selados num cofre. Deve ser
// chamada no início, antes de decidir se a pasta ficou aberta.
func Recuperar(pasta string) error {
	dir, base := filepath.Split(filepath.Clean(pasta))
	if dir == "" {
		dir = "."
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	base = strings.ToLower(base) // NTFS não diferencia maiúsculas
	var erros []error
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if n == base+sufixoAbrindo || n == base+sufixoApagando || strings.HasPrefix(n, base+sufixoApagando+"-") {
			erros = append(erros, apagarArvore(filepath.Join(dir, e.Name())))
		}
	}
	return errors.Join(erros...)
}

// esperasRenomear: pausas entre tentativas de tirar a pasta do lugar (um
// antivírus ou indexador costuma soltar o arquivo em instantes).
var esperasRenomear = []time.Duration{
	200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond,
	1600 * time.Millisecond, 3200 * time.Millisecond,
}

func renomearComInsistencia(de, para string) error {
	err := renomearPasta(de, para)
	for _, d := range esperasRenomear {
		if err == nil {
			return nil
		}
		time.Sleep(d)
		err = renomearPasta(de, para)
	}
	return err
}

// Apagar sobrescreve com zeros e remove o arquivo ou a pasta inteira (com
// a mesma ressalva de pendrive/SSD de apagarConteudo). Inexistente = nil.
func Apagar(caminho string) error { return apagarSeExiste(caminho) }

func dentro(pasta, caminho string) bool {
	rel, err := filepath.Rel(pasta, caminho)
	if err != nil {
		return false
	}
	return rel == "." || filepath.IsLocal(rel)
}

// dentroFisico sobe pelos pais de caminho procurando a própria pasta
// (os.SameFile), o que pega junções, maiúsculas diferentes e outros
// caminhos que a comparação textual de dentro não vê.
func dentroFisico(pasta fs.FileInfo, caminho string) bool {
	for d := filepath.Dir(caminho); ; {
		if fi, err := os.Stat(d); err == nil && os.SameFile(fi, pasta) {
			return true
		}
		pai := filepath.Dir(d)
		if pai == d {
			return false
		}
		d = pai
	}
}

func gravarTmp(tmp, pasta string, cab, chave []byte) (err error) {
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("cofre: criar %s: %w", tmp, err)
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = cerr
		}
	}()
	bw := bufio.NewWriterSize(f, 64*1024)
	if _, err := bw.Write(cab); err != nil {
		return err
	}
	sel, err := novoSelador(bw, chave, cab)
	if err != nil {
		return err
	}
	defer sel.limpar()
	if err := empacotar(sel, pasta); err != nil {
		return err
	}
	if err := sel.Close(); err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	return f.Sync()
}

// empacotar escreve o tar de pasta em w. Recusa o que não for arquivo
// regular ou diretório (links, junções...), pois Abrir não os aceitaria.
func empacotar(w io.Writer, pasta string) error {
	tw := tar.NewWriter(w)
	err := filepath.WalkDir(pasta, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == pasta {
			return nil
		}
		rel, err := filepath.Rel(pasta, p)
		if err != nil {
			return err
		}
		nome := filepath.ToSlash(rel)
		fi, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case fi.Mode().IsDir():
			return tw.WriteHeader(&tar.Header{
				Typeflag: tar.TypeDir, Name: nome + "/", Mode: 0o700, ModTime: fi.ModTime(),
			})
		case fi.Mode().IsRegular():
			if err := tw.WriteHeader(&tar.Header{
				Typeflag: tar.TypeReg, Name: nome, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime(),
			}); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			if _, err := io.CopyN(tw, f, fi.Size()); err != nil {
				return fmt.Errorf("cofre: ler %s: %w", nome, err)
			}
			return nil
		default:
			return fmt.Errorf("cofre: %s não é arquivo nem pasta (link?); não dá para guardar", nome)
		}
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

// apagarConteudo sobrescreve com zeros e remove tudo dentro de pasta.
// Continua mesmo com erro para apagar o máximo possível.
//
// A sobrescrita é só um esforço: em pendrive/SSD o nivelamento de desgaste
// pode gravar os zeros em outras células e deixar os dados antigos lá. A
// proteção real é o perfil só existir em claro durante a sessão.
func apagarConteudo(pasta string) error {
	ents, err := os.ReadDir(pasta)
	if err != nil {
		return err
	}
	var erros []error
	for _, e := range ents {
		erros = append(erros, apagar(filepath.Join(pasta, e.Name())))
	}
	return errors.Join(erros...)
}

func apagar(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	var erros []error
	switch {
	case fi.IsDir():
		erros = append(erros, apagarConteudo(p))
	case fi.Mode().IsRegular():
		erros = append(erros, zerar(p, fi))
	}
	if err := os.Remove(p); err != nil {
		// Arquivo somente leitura no Windows não sai sem tirar o atributo.
		if os.Chmod(p, 0o600) == nil {
			err = os.Remove(p)
		}
		erros = append(erros, err)
	}
	return errors.Join(erros...)
}

func zerar(p string, fi fs.FileInfo) error {
	if fi.Mode().Perm()&0o200 == 0 {
		os.Chmod(p, 0o600)
	}
	f, err := os.OpenFile(p, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = io.CopyN(f, zeros{}, fi.Size())
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// Abrir decifra arquivo e extrai em pasta, que precisa estar vazia ou não
// existir. Nada é criado em pasta antes de o arquivo inteiro ser
// verificado. A senha não é alterada (ver Fechar).
func Abrir(arquivo, pasta string, senha []byte) error {
	tem, err := PastaAberta(pasta)
	if err != nil {
		return fmt.Errorf("cofre: pasta de destino: %w", err)
	}
	if tem {
		return ErrPastaNaoVazia
	}

	f, err := os.Open(arquivo)
	if err != nil {
		return fmt.Errorf("cofre: %w", err)
	}
	defer f.Close()
	cab, err := lerCabecalho(f)
	if err != nil {
		return err
	}
	chave := derivar(senha, cab)
	defer clear(chave)

	// 1ª passada: autentica tudo e valida os nomes, sem gravar nada.
	if err := percorrer(f, cab, chave, nil); err != nil {
		return err
	}
	// 2ª passada: extrai. Cada bloco é autenticado de novo antes de usado.
	if _, err := f.Seek(int64(tamCabecalho), io.SeekStart); err != nil {
		return err
	}
	// Extrai numa pasta irmã e só a põe no lugar quando completa: uma queda
	// no meio deixa restos em pasta+".abrindo" (Recuperar apaga), nunca um
	// perfil parcial que pareceria "sessão que caiu" e seria selado.
	abrindo := pasta + sufixoAbrindo
	if err := apagarSeExiste(abrindo); err != nil {
		return fmt.Errorf("cofre: restos de abertura em %s: %w", abrindo, err)
	}
	limpar := func(err error) error {
		if lerr := apagarSeExiste(abrindo); lerr != nil {
			return errors.Join(err, fmt.Errorf("cofre: limpeza após falha: %w", lerr))
		}
		return err
	}
	if err := os.MkdirAll(abrindo, 0o700); err != nil {
		return limpar(err)
	}
	if err := percorrer(f, cab, chave, extrator(abrindo)); err != nil {
		return limpar(err)
	}
	// pasta vazia sai (Remove falha se alguém escreveu nela no meio tempo)
	if err := os.Remove(pasta); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return limpar(fmt.Errorf("cofre: pasta de destino: %w", err))
	}
	if err := renomearPasta(abrindo, pasta); err != nil {
		err = limpar(fmt.Errorf("cofre: pôr o perfil no lugar: %w", err))
		os.MkdirAll(pasta, 0o700)
		return err
	}
	return nil
}

// ConferirSenha diz se senha abre arquivo, autenticando só o cabeçalho e o
// primeiro bloco (o mesmo critério de ErrSenhaErrada em Abrir), sem gravar
// nada. Serve para conferir a senha antes de um Fechar que substituiria o
// cofre: Fechar aceita qualquer senha e trocaria a senha por um erro de
// digitação. nil = senha certa; ErrSenhaErrada; ErrFormato; erro de E/S.
func ConferirSenha(arquivo string, senha []byte) error {
	f, err := os.Open(arquivo)
	if err != nil {
		return fmt.Errorf("cofre: %w", err)
	}
	defer f.Close()
	cab, err := lerCabecalho(f)
	if err != nil {
		return err
	}
	chave := derivar(senha, cab)
	defer clear(chave)
	ab, err := novoAbridor(bufio.NewReaderSize(f, 64*1024), chave, cab)
	if err != nil {
		return err
	}
	defer ab.limpar()
	return ab.proximo()
}

// verificarArquivo confere um cofre recém-gravado com a chave já derivada.
func verificarArquivo(arquivo string, chave []byte) error {
	f, err := os.Open(arquivo)
	if err != nil {
		return err
	}
	defer f.Close()
	cab, err := lerCabecalho(f)
	if err != nil {
		return err
	}
	return percorrer(f, cab, chave, nil)
}

// percorrer decifra o corpo (r posicionado logo após o cabeçalho), valida
// cada entrada do tar e, se gravar != nil, entrega cada uma a gravar. Lê
// até o fim do fluxo cifrado para autenticar também o último bloco.
func percorrer(r io.Reader, cab, chave []byte, gravar func(*tar.Header, io.Reader) error) error {
	ab, err := novoAbridor(bufio.NewReaderSize(r, 64*1024), chave, cab)
	if err != nil {
		return err
	}
	defer ab.limpar()
	tr := tar.NewReader(ab)
	vistos := map[string]bool{} // nome em minúsculas -> é diretório
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return erroLeitura(err)
		}
		nome, err := validar(h, vistos)
		if err != nil {
			return err
		}
		if gravar != nil {
			h.Name = nome
			if err := gravar(h, tr); err != nil {
				return erroLeitura(err)
			}
		}
	}
	// O tar acaba antes do fluxo; o restante precisa autenticar também.
	if _, err := io.Copy(io.Discard, ab); err != nil {
		return erroLeitura(err)
	}
	return nil
}

// erroLeitura preserva os erros do cofre; outro erro de parse num fluxo
// autenticado indica tar malformado.
func erroLeitura(err error) error {
	for _, e := range []error{ErrSenhaErrada, ErrCorrompido, ErrConteudoInvalido} {
		if errors.Is(err, e) {
			return err
		}
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return err
	}
	return fmt.Errorf("%w: tar: %v", ErrConteudoInvalido, err)
}

// validar devolve o nome limpo (barra normal, sem barra final) ou erro.
func validar(h *tar.Header, vistos map[string]bool) (string, error) {
	ruim := func(motivo string) (string, error) {
		return "", fmt.Errorf("%w: %q: %s", ErrConteudoInvalido, h.Name, motivo)
	}
	var dir bool
	switch h.Typeflag {
	case tar.TypeReg:
	case tar.TypeDir:
		dir = true
	default:
		return ruim("tipo de entrada não permitido (só arquivo e pasta)")
	}
	nome := h.Name
	if dir {
		nome = strings.TrimSuffix(nome, "/")
	}
	if nome == "" {
		return ruim("nome vazio")
	}
	if strings.ContainsAny(nome, "\\:\x00") {
		return ruim("contrabarra, dois-pontos ou NUL")
	}
	if strings.HasPrefix(nome, "/") {
		return ruim("caminho absoluto")
	}
	partes := strings.Split(nome, "/")
	for _, p := range partes {
		if p == "" || p == "." || p == ".." {
			return ruim("componente vazio, . ou ..")
		}
		// O Windows descarta ponto e espaço finais: "a." viraria "a".
		if strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") {
			return ruim("componente termina em ponto ou espaço")
		}
	}
	// IsLocal também barra nomes reservados do Windows (CON, NUL...).
	if !filepath.IsLocal(filepath.FromSlash(nome)) {
		return ruim("caminho fora da pasta")
	}
	if h.Size < 0 {
		return ruim("tamanho negativo")
	}
	// NTFS não diferencia maiúsculas: compara em minúsculas.
	// Pasta repetida (explícita depois de implícita) é inofensiva; qualquer
	// repetição envolvendo arquivo não é.
	chave := strings.ToLower(nome)
	if ehDir, ok := vistos[chave]; ok && !(dir && ehDir) {
		return ruim("entrada duplicada")
	}
	for i := 1; i < len(partes); i++ {
		pai := strings.ToLower(strings.Join(partes[:i], "/"))
		if ehDir, ok := vistos[pai]; ok && !ehDir {
			return ruim("pasta pai é um arquivo")
		}
		vistos[pai] = true // pasta implícita
	}
	vistos[chave] = dir
	return nome, nil
}

func extrator(pasta string) func(*tar.Header, io.Reader) error {
	return func(h *tar.Header, r io.Reader) error {
		destino := filepath.Join(pasta, filepath.FromSlash(h.Name))
		if !dentro(pasta, destino) {
			return fmt.Errorf("%w: %q fora da pasta", ErrConteudoInvalido, h.Name)
		}
		if h.Typeflag == tar.TypeDir {
			return os.MkdirAll(destino, 0o700)
		}
		if err := os.MkdirAll(filepath.Dir(destino), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(destino, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.CopyN(f, r, h.Size)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		if !h.ModTime.IsZero() {
			os.Chtimes(destino, h.ModTime, h.ModTime) // cosmético
		}
		return nil
	}
}

// ---- criptografia ----

func novoCabecalho() ([]byte, error) {
	cab := make([]byte, tamCabecalho)
	copy(cab, magica)
	if _, err := rand.Read(cab[len(magica):]); err != nil {
		return nil, fmt.Errorf("cofre: gerar sal/nonce: %w", err)
	}
	return cab, nil
}

func lerCabecalho(r io.Reader) ([]byte, error) {
	cab := make([]byte, tamCabecalho)
	if _, err := io.ReadFull(r, cab); err != nil {
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return nil, ErrFormato
		}
		return nil, err
	}
	if string(cab[:len(magica)]) != magica {
		return nil, ErrFormato
	}
	return cab, nil
}

func derivar(senha, cab []byte) []byte {
	sal := cab[len(magica) : len(magica)+tamSal]
	return argon2.IDKey(senha, sal, argonTime, argonMemoria, argonThreads, tamChave)
}

func novoAEAD(chave []byte) (cipher.AEAD, error) {
	// O AES guarda internamente a chave expandida, que não temos como
	// zerar; zeramos a nossa cópia ao sair.
	b, err := aes.NewCipher(chave)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func nonceBloco(cab []byte, i uint64) []byte {
	n := make([]byte, tamNonce)
	copy(n, cab[len(magica)+tamSal:])
	var ib [8]byte
	binary.BigEndian.PutUint64(ib[:], i)
	for k := range ib {
		n[tamNonce-8+k] ^= ib[k]
	}
	return n
}

func aadBloco(cab []byte, i uint64, final bool) []byte {
	aad := make([]byte, 0, tamCabecalho+9)
	aad = append(aad, cab...)
	aad = binary.BigEndian.AppendUint64(aad, i)
	if final {
		return append(aad, 1)
	}
	return append(aad, 0)
}

// selador cifra o que recebe em blocos. Um bloco cheio só é selado quando
// chega mais dado, para que o último bloco (mesmo cheio) saia como final
// no Close.
type selador struct {
	w    io.Writer
	aead cipher.AEAD
	cab  []byte
	i    uint64
	buf  []byte
	out  []byte
}

func novoSelador(w io.Writer, chave, cab []byte) (*selador, error) {
	aead, err := novoAEAD(chave)
	if err != nil {
		return nil, err
	}
	return &selador{
		w: w, aead: aead, cab: cab,
		buf: make([]byte, 0, tamBloco),
		out: make([]byte, 0, tamBloco+tagSize),
	}, nil
}

func (s *selador) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		if len(s.buf) == tamBloco {
			if err := s.selar(false); err != nil {
				return n, err
			}
		}
		k := min(tamBloco-len(s.buf), len(p))
		s.buf = append(s.buf, p[:k]...)
		p = p[k:]
		n += k
	}
	return n, nil
}

func (s *selador) Close() error { return s.selar(true) }

func (s *selador) selar(final bool) error {
	s.out = s.aead.Seal(s.out[:0], nonceBloco(s.cab, s.i), s.buf, aadBloco(s.cab, s.i, final))
	clear(s.buf)
	s.buf = s.buf[:0]
	s.i++
	_, err := s.w.Write(s.out)
	return err
}

func (s *selador) limpar() { clear(s.buf[:cap(s.buf)]) }

// abridor decifra os blocos em fluxo; só entrega texto claro de bloco
// autenticado.
type abridor struct {
	r     *bufio.Reader
	aead  cipher.AEAD
	cab   []byte
	i     uint64
	in    []byte
	claro []byte
	pos   int
	fim   bool
}

func novoAbridor(r *bufio.Reader, chave, cab []byte) (*abridor, error) {
	aead, err := novoAEAD(chave)
	if err != nil {
		return nil, err
	}
	return &abridor{
		r: r, aead: aead, cab: cab,
		in:    make([]byte, tamBloco+tagSize),
		claro: make([]byte, 0, tamBloco),
	}, nil
}

func (a *abridor) Read(p []byte) (int, error) {
	for a.pos == len(a.claro) {
		if a.fim {
			return 0, io.EOF
		}
		if err := a.proximo(); err != nil {
			return 0, err
		}
	}
	n := copy(p, a.claro[a.pos:])
	a.pos += n
	return n, nil
}

func (a *abridor) proximo() error {
	n, err := io.ReadFull(a.r, a.in)
	final := false
	switch err {
	case nil:
		// Bloco cheio: é o final se não houver mais nada depois.
		if _, perr := a.r.Peek(1); perr == io.EOF {
			final = true
		} else if perr != nil {
			return perr
		}
	case io.EOF, io.ErrUnexpectedEOF:
		final = true // bloco curto só pode ser o último
	default:
		return err
	}
	if n == 0 && a.i == 0 {
		return ErrFormato // cabeçalho sem nenhum bloco
	}
	if n < tagSize {
		return a.falha()
	}
	claro, err := a.aead.Open(a.claro[:0], nonceBloco(a.cab, a.i), a.in[:n], aadBloco(a.cab, a.i, final))
	if err != nil {
		return a.falha()
	}
	a.claro, a.pos, a.fim = claro, 0, final
	a.i++
	return nil
}

func (a *abridor) falha() error {
	if a.i == 0 {
		return ErrSenhaErrada
	}
	return fmt.Errorf("%w (bloco %d)", ErrCorrompido, a.i)
}

func (a *abridor) limpar() {
	clear(a.claro[:cap(a.claro)])
	clear(a.in)
}

// cifrar grava em w um cofre completo (cabeçalho + blocos) com o texto
// claro lido de r. Usado pelos testes para montar cofres à mão.
func cifrar(w io.Writer, r io.Reader, senha []byte) error {
	cab, err := novoCabecalho()
	if err != nil {
		return err
	}
	chave := derivar(senha, cab)
	defer clear(chave)
	if _, err := w.Write(cab); err != nil {
		return err
	}
	s, err := novoSelador(w, chave, cab)
	if err != nil {
		return err
	}
	defer s.limpar()
	if _, err := io.Copy(s, r); err != nil {
		return err
	}
	return s.Close()
}
