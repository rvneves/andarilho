package tor

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Bins reúne os caminhos dos binários do Tor já no disco. O transporte
// snowflake é provido pelo próprio lyrebird (pt_config.json do Tor), então
// não há binário separado para ele.
type Bins struct {
	Tor, Lyrebird, GeoIP string
}

// Extrair copia os arquivos de fsys (sob "bin/") para destino, conferindo
// cada um contra somas (nome → SHA-256 hex). É idempotente por hash: um
// arquivo já presente e com o hash certo não é reescrito. Hash do embutido
// diferente do esperado aborta sem escrever.
func Extrair(fsys fs.FS, destino string, somas map[string]string) (Bins, error) {
	if err := os.MkdirAll(destino, 0o755); err != nil {
		return Bins{}, err
	}
	var b Bins
	for nome, soma := range somas {
		dados, err := fs.ReadFile(fsys, "bin/"+nome)
		if err != nil {
			return Bins{}, err
		}
		if h := somaHex(dados); h != soma {
			return Bins{}, fmt.Errorf("tor: %s com hash %s, esperado %s", nome, h, soma)
		}
		alvo := filepath.Join(destino, nome)
		if !jaConfere(alvo, soma) {
			if err := os.WriteFile(alvo, dados, 0o755); err != nil {
				return Bins{}, err
			}
		}
		atribuir(&b, nome, alvo)
	}
	return b, nil
}

func atribuir(b *Bins, nome, caminho string) {
	switch nome {
	case "tor.exe":
		b.Tor = caminho
	case "lyrebird.exe":
		b.Lyrebird = caminho
	case "geoip":
		b.GeoIP = caminho
	}
}

func jaConfere(caminho, soma string) bool {
	dados, err := os.ReadFile(caminho)
	return err == nil && somaHex(dados) == soma
}

func somaHex(dados []byte) string {
	h := sha256.Sum256(dados)
	return hex.EncodeToString(h[:])
}
