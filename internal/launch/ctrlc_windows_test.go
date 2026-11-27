package launch

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// filhoCtrlC roda no processo filho: segura o Ctrl+C, avisa e espera.
func filhoCtrlC() {
	soltar := SegurarCtrlC()
	if os.Getenv("ANDARILHO_TEST_CTRLC") == "aninhado" {
		// um Executar dentro do período segurado não pode soltar o Ctrl+C
		env := append(os.Environ(), "ANDARILHO_TEST_CTRLC=", "ANDARILHO_TEST_EXIT=0")
		Executar(os.Args[0], env, os.TempDir(), nil, nil, nil)
	}
	fmt.Println("pronto")
	time.Sleep(3 * time.Second)
	soltar()
	os.Exit(0)
}

func ctrlBreakNoFilho(t *testing.T, modo string) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "ANDARILHO_TEST_CTRLC="+modo)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	linha, _ := bufio.NewReader(out).ReadString('\n')
	if strings.TrimSpace(linha) != "pronto" {
		cmd.Process.Kill()
		t.Fatalf("filho disse %q", linha)
	}
	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid)); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		t.Skipf("sem console para mandar Ctrl+Break: %v", err)
	}
	cmd.Wait()
	return cmd.ProcessState.ExitCode()
}

func TestSegurarCtrlCSobrevive(t *testing.T) {
	if cod := ctrlBreakNoFilho(t, "simples"); cod != 0 {
		t.Fatalf("filho morreu com Ctrl+Break: código %#x", uint32(cod))
	}
}

func TestExecutarNaoSoltaCtrlCDeQuemSegura(t *testing.T) {
	if cod := ctrlBreakNoFilho(t, "aninhado"); cod != 0 {
		t.Fatalf("depois do Executar, Ctrl+Break matou o filho: código %#x", uint32(cod))
	}
}
