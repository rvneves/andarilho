package main

import (
	"os/exec"
	"syscall"

	"github.com/rvneves/andarilho/internal/app"
	"github.com/rvneves/andarilho/internal/idioma"
	"golang.org/x/sys/windows"
)

// argsConsole monta os argumentos do processo-filho que roda o fluxo de
// console: sempre --rodar e --idioma; repassa --debug e --manter-log se ativos.
func argsConsole(o app.Opcoes, id idioma.Idioma) []string {
	args := []string{"--rodar", "--idioma=" + string(id)}
	if o.Debug {
		args = append(args, "--debug")
	}
	if o.ManterLog {
		args = append(args, "--manter-log")
	}
	return args
}

// comandoConsole prepara o processo-filho em um console novo (a GUI não tem
// console; o Claude Code é um programa de terminal).
func comandoConsole(exe string, o app.Opcoes, id idioma.Idioma) *exec.Cmd {
	cmd := exec.Command(exe, argsConsole(o, id)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	return cmd
}
