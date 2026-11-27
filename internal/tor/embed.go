package tor

import "embed"

// BinFS carrega os binários do Tor embutidos (BSD, redistribuíveis):
// tor.exe, lyrebird.exe (obfs4 e snowflake) e geoip.
//
//go:embed bin/tor.exe bin/lyrebird.exe bin/geoip
var BinFS embed.FS

// Versao marca o conjunto de binários embutidos (Tor Expert Bundle).
const Versao = "16.0.3"

// Somas devolve os SHA-256 esperados de cada binário embutido.
func Somas() map[string]string {
	return map[string]string{
		"tor.exe":      "a6fddb8087ece9e931b565a7289ed9e4da593c4d76db2ce16406884e83dd82b9",
		"lyrebird.exe": "a4db7e0d98079297231b804dee9f530face815bc1127b19636a158eef77a417c",
		"geoip":        "f4c082786dcf75f97c49c99a9dcb223f7db41ff625359fe3f2bfbd03e6ee0b3d",
	}
}
