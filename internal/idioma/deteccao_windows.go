package idioma

import "golang.org/x/sys/windows"

// GetUserDefaultUILanguage não é exportado pelo x/sys/windows v0.50.0, então
// chamamos o proc do kernel32 direto. Devolve um LANGID (uint16), sem argumentos.
var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procGetUserDefaultUIL = kernel32.NewProc("GetUserDefaultUILanguage")
)

// Detectar lê o idioma de interface do usuário no Windows e devolve PT ou EN.
// Usa só o idioma primário (os 10 bits baixos do LANGID).
func Detectar() Idioma {
	r, _, _ := procGetUserDefaultUIL.Call()
	return DeLangID(uint16(r) & 0x3ff)
}
