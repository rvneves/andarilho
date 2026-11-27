package launch

import (
	"os"
	"os/signal"
)

// SegurarCtrlC faz o Andarilho sobreviver ao Ctrl+C (e Ctrl+Break) até
// soltar ser chamada. No Windows, signal.Ignore NÃO protege: o runtime só
// avisa ao console que tratou o evento quando há um Notify registrado; sem
// isso o tratador padrão encerra o processo. Por isso registramos um canal
// (com buffer, sinais extras são descartados) e nunca o lemos.
//
// Pode ser aninhada: cada chamada tem o próprio canal e soltar só remove
// o seu, então um Executar dentro de um período segurado pelo chamador não
// devolve o Ctrl+C ao padrão.
func SegurarCtrlC() (soltar func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	return func() { signal.Stop(c) }
}
