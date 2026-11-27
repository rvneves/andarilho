//go:build !windows

package launch

import "os/exec"

// iniciarNoJob fora do Windows só inicia o processo (o Andarilho é só
// Windows; isto mantém o pacote compilando).
func iniciarNoJob(cmd *exec.Cmd) (func(), error) {
	return func() {}, cmd.Start()
}

// IniciarNoJob: ver versão Windows.
func IniciarNoJob(cmd *exec.Cmd) (func(), error) { return iniciarNoJob(cmd) }
