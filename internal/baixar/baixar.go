// Package baixar baixa e verifica o Claude Code e o PortableGit.
package baixar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrHashDiferente indica que o SHA-256 do arquivo baixado nao confere.
var ErrHashDiferente = errors.New("baixar: SHA-256 diferente do esperado")

// ErrParado indica que o download ficou tempoParada sem receber nenhum byte.
// O .parcial fica no disco: a proxima tentativa continua de onde parou.
var ErrParado = errors.New("baixar: download parado (a rede ficou sem mandar dados)")

// tempoParada e quanto tempo sem receber nenhum byte faz desistir do
// download. Nao ha limite de tempo total: numa rede lenta, mas andando, o
// download vai ate o fim (Ruling R12). Variavel para os testes.
var tempoParada = 60 * time.Second

// Arquivo baixa url para destino, conferindo o SHA-256 (hex) do arquivo
// inteiro. O download vai para destino+".parcial"; se ja houver um .parcial
// (tentativa anterior interrompida), pede so o resto com Range e confere o
// Content-Range da resposta. Servidor que ignora o Range (200) ou responde
// um trecho que nao emenda: recomeca do zero. Se o arquivo retomado nao
// conferir, baixa uma vez do zero antes de desistir (o .parcial antigo pode
// estar estragado). Hash errado apaga o .parcial; falha de rede ou parada
// (ErrParado) o mantem para a proxima tentativa.
func Arquivo(ctx context.Context, cli *http.Client, url, destino, sha256hex string) error {
	parcial := destino + ".parcial"
	h := sha256.New()
	retomado, err := baixarParcial(ctx, cli, url, parcial, h, true)
	if err != nil {
		return err
	}
	if !confere(h, sha256hex) && retomado {
		h.Reset()
		if _, err := baixarParcial(ctx, cli, url, parcial, h, false); err != nil {
			return err
		}
	}
	if !confere(h, sha256hex) {
		os.Remove(parcial)
		return ErrHashDiferente
	}
	return os.Rename(parcial, destino)
}

func confere(h hash.Hash, sha256hex string) bool {
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sha256hex)
}

var reContentRange = regexp.MustCompile(`^bytes (\d+)-\d+/(\d+|\*)$`)

// inicioContentRange devolve o primeiro byte do Content-Range ("bytes a-b/n").
func inicioContentRange(v string) (int64, bool) {
	m := reContentRange.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	return n, err == nil
}

// baixarParcial deixa parcial com o corpo inteiro de url, acumulando em h o
// hash do arquivo completo. retomar=true aproveita o que ja existe em parcial
// (Range); devolve se aproveitou.
func baixarParcial(pai context.Context, cli *http.Client, url, parcial string, h hash.Hash, retomar bool) (bool, error) {
	var ja int64
	if fi, err := os.Stat(parcial); retomar && err == nil && fi.Mode().IsRegular() {
		ja = fi.Size()
	}
	ctx, cancel := context.WithCancelCause(pai)
	defer cancel(nil)
	vigia := time.AfterFunc(tempoParada, func() { cancel(ErrParado) })
	defer vigia.Stop()
	parou := func(err error) error {
		if errors.Is(context.Cause(ctx), ErrParado) {
			return fmt.Errorf("baixar %s: %w", url, ErrParado)
		}
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	if ja > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", ja))
	}
	resp, err := cli.Do(req)
	if err != nil {
		return false, parou(err)
	}
	defer resp.Body.Close()

	// recomeçar do zero: com o vigia e a conexão desta tentativa encerrados
	doZero := func() (bool, error) {
		vigia.Stop()
		resp.Body.Close()
		return baixarParcial(pai, cli, url, parcial, h, false)
	}
	var f *os.File
	retomado := false
	switch {
	case ja > 0 && resp.StatusCode == http.StatusPartialContent:
		if inicio, ok := inicioContentRange(resp.Header.Get("Content-Range")); !ok || inicio != ja {
			return doZero() // nao emenda
		}
		f, err = os.OpenFile(parcial, os.O_RDWR, 0o644)
		if err != nil {
			return false, err
		}
		// o hash cobre o arquivo inteiro: primeiro o que ja estava no disco
		if n, err := io.Copy(h, f); err != nil || n != ja {
			f.Close()
			return false, fmt.Errorf("ler %s: %d de %d bytes: %v", parcial, n, ja, err)
		}
		retomado = true
	case ja > 0 && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		return doZero()
	case resp.StatusCode == http.StatusOK: // inclui servidor que ignora Range
		f, err = os.Create(parcial)
		if err != nil {
			return false, err
		}
	default:
		return false, fmt.Errorf("baixar %s: HTTP %d", url, resp.StatusCode)
	}

	_, err = io.Copy(io.MultiWriter(f, h), &leitorVigiado{r: resp.Body, vigia: vigia})
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return retomado, parou(err) // o .parcial fica para retomar
	}
	return retomado, nil
}

// leitorVigiado adia o vigia de parada a cada byte recebido.
type leitorVigiado struct {
	r     io.Reader
	vigia *time.Timer
}

func (l *leitorVigiado) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if n > 0 {
		l.vigia.Reset(tempoParada)
	}
	return n, err
}

// ler baixa um corpo pequeno de texto (limitado a 1 MiB).
func ler(ctx context.Context, cli *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}
