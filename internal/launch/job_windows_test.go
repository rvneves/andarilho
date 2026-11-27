package launch

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// netoVivo diz se o processo pid ainda roda (espera até ate por ele sair).
func netoVivo(t *testing.T, pid int, ate time.Duration) bool {
	t.Helper()
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return false // já não existe
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, uint32(ate/time.Millisecond))
	if ev == uint32(windows.WAIT_TIMEOUT) {
		windows.TerminateProcess(h, 1) // não deixa lixo do teste rodando
		return true
	}
	return false
}

func TestExecutarMataNetos(t *testing.T) { // revisão final, item 6
	arq := filepath.Join(t.TempDir(), "neto.pid")
	env := append(os.Environ(), "ANDARILHO_TEST_NETO="+arq)
	cod, err := Executar(os.Args[0], env, t.TempDir(), strings.NewReader(""), io.Discard, io.Discard)
	if err != nil || cod != 0 {
		t.Fatalf("cod=%d err=%v", cod, err)
	}
	b, err := os.ReadFile(arq)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(b))
	if netoVivo(t, pid, 5*time.Second) {
		t.Fatalf("neto %d sobreviveu ao Executar", pid)
	}
}
