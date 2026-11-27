// Package idioma detecta o idioma de interface e resolve qual usar.
package idioma

// Idioma é o código curto de um idioma suportado.
type Idioma string

const (
	PT Idioma = "pt"
	EN Idioma = "en"
)

// langPortugues é o id primário (LANG_PORTUGUESE) do Windows.
const langPortugues = 0x16

// DeLangID mapeia o id primário de idioma do Windows para um Idioma: português
// vira PT; qualquer outro vira EN (inglês é o padrão).
func DeLangID(primario uint16) Idioma {
	if primario == langPortugues {
		return PT
	}
	return EN
}

// Valida diz se s é um código de idioma suportado ("pt" ou "en").
func Valida(s string) bool {
	return s == string(PT) || s == string(EN)
}

// Resolver escolhe o idioma por precedência: flag > config > detecção do SO.
// Valores vazios ou inválidos cedem ao próximo nível.
func Resolver(flag, doConfig string, detectar func() Idioma) Idioma {
	if Valida(flag) {
		return Idioma(flag)
	}
	if Valida(doConfig) {
		return Idioma(doConfig)
	}
	return detectar()
}
