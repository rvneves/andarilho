package diag

import (
	"crypto/x509"
	_ "embed"
	"sync"
)

//go:embed raizes-publicas.pem
var raizesPublicasPEM []byte

var (
	raizesPublicasPool *x509.CertPool
	raizesPublicasOnce sync.Once
)

// RaizesPublicas devolve as CAs públicas embutidas (Mozilla CA bundle),
// independentes da loja do Windows. Servem para detectar inspeção de HTTPS:
// um certificado que o Windows confia mas estas raízes não vem de uma raiz
// injetada na máquina.
func RaizesPublicas() *x509.CertPool {
	raizesPublicasOnce.Do(func() {
		p := x509.NewCertPool()
		p.AppendCertsFromPEM(raizesPublicasPEM)
		raizesPublicasPool = p
	})
	return raizesPublicasPool
}
