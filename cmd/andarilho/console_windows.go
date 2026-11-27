package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rvneves/andarilho/internal/layout"
	"golang.org/x/sys/windows"
)

// garantirConsole liga stdin/stdout/stderr ao console. Um exe de subsistema GUI
// (-H=windowsgui) iniciado com CREATE_NEW_CONSOLE ganha um console, mas o
// os/exec do pai passa NUL como std handles do filho — então, sem isto, a
// leitura do teclado devolve EOF na hora (a senha "responde" sozinha) e o
// Claude Code, que herda esses handles, não roda.
//
// Abre os buffers reais do console (CONIN$/CONOUT$), os registra como std
// handles do processo (SetStdHandle, para o claude.exe neto herdar) e os liga
// ao os.Stdin/Stdout/Stderr do Go. Se não houver console, cria um (AllocConsole).
func garantirConsole(l layout.Layout) {
	reg := func(msg string) { registrarConsoleInit(l, msg) }

	if temConsole() == 0 {
		if err := allocConsole(); err != nil {
			reg("sem console e AllocConsole falhou: " + err.Error())
			return
		}
		reg("AllocConsole: criado")
	}

	conin, err := abrirConsoleBuffer("CONIN$")
	if err != nil {
		reg("CONIN$ falhou: " + err.Error())
	} else {
		windows.SetStdHandle(windows.STD_INPUT_HANDLE, conin)
		os.Stdin = os.NewFile(uintptr(conin), "CONIN$")
		reg(fmt.Sprintf("CONIN$ ok (handle %d)", conin))
	}

	conout, err := abrirConsoleBuffer("CONOUT$")
	if err != nil {
		reg("CONOUT$ falhou: " + err.Error())
	} else {
		windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, conout)
		windows.SetStdHandle(windows.STD_ERROR_HANDLE, conout)
		os.Stdout = os.NewFile(uintptr(conout), "CONOUT$")
		os.Stderr = os.NewFile(uintptr(conout), "CONOUT$")
		reg(fmt.Sprintf("CONOUT$ ok (handle %d)", conout))
	}
}

// abrirConsoleBuffer abre um buffer do console (CONIN$ ou CONOUT$) com leitura e
// escrita, OPEN_EXISTING — o jeito padrão de pegar o console ativo.
func abrirConsoleBuffer(nome string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(nome)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(p,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, 0, 0)
}

var (
	kernel32           = windows.NewLazySystemDLL("kernel32.dll")
	procAllocConsole   = kernel32.NewProc("AllocConsole")
	procGetConsoleWind = kernel32.NewProc("GetConsoleWindow")
)

func allocConsole() error {
	r, _, err := procAllocConsole.Call()
	if r == 0 {
		return err
	}
	return nil
}

// temConsole devolve o HWND do console (0 = sem console).
func temConsole() uintptr {
	r, _, _ := procGetConsoleWind.Call()
	return r
}

// registrarConsoleInit grava uma linha de diagnóstico em
// Andarilho-dados\logs\console-init-<data>.txt (sem segredos), para confirmar se
// o console foi ligado. Falhar aqui é silencioso.
func registrarConsoleInit(l layout.Layout, msg string) {
	dir := filepath.Join(l.Dados, "logs")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "console-init.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\n", time.Now().Format("15:04:05.000"), msg)
}
