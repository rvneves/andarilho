package launch

import (
	"io"
	"os"
	"os/exec"

	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rvneves/andarilho/internal/layout"
)

// obter devolve os valores de uma chave, sem diferenciar maiusculas.
func obter(env []string, chave string) []string {
	var r []string
	for _, kv := range env {
		i := strings.Index(kv[1:], "=") + 1
		if i > 0 && strings.EqualFold(kv[:i], chave) {
			r = append(r, kv[i+1:])
		}
	}
	return r
}

func um(t *testing.T, env []string, chave string) string {
	t.Helper()
	v := obter(env, chave)
	if len(v) != 1 {
		t.Fatalf("%s: %d ocorrencias (%v)", chave, len(v), v)
	}
	return v[0]
}

const bash = `E:\Andarilho-dados\programas\git\bin\bash.exe`

func amb(base ...string) []string {
	l := layout.Novo(`E:\a.exe`)
	return Ambiente(l, "http://andarilho:tok@127.0.0.1:18777", bash, base)
}

func TestAmbienteRemoveHerdados(t *testing.T) {
	env := amb("HTTPS_PROXY=x", "ANTHROPIC_API_KEY=k", "https_proxy=x", "Anthropic_Api_Key=k",
		"ALL_PROXY=a", "no_proxy=z", "CLAUDE_CODE_USE_BEDROCK=1", "CLAUDECODE=1", "claude_config_dir=zz",
		"NODE_OPTIONS=--x", "NODE_EXTRA_CA_CERTS=c.pem", "FOO=bar", "=C:=C:\\")
	for _, kv := range env {
		u := strings.ToUpper(kv)
		if strings.Contains(kv, "=x") || strings.HasPrefix(u, "ANTHROPIC_") || strings.HasPrefix(u, "ALL_PROXY") ||
			strings.HasPrefix(u, "NODE_") || strings.HasPrefix(u, "CLAUDECODE=") || strings.Contains(kv, "zz") ||
			strings.HasPrefix(u, "CLAUDE_CODE_USE") || strings.Contains(kv, "=k") || strings.Contains(kv, "=z") {
			t.Fatalf("sobrou %q", kv)
		}
	}
	if um(t, env, "FOO") != "bar" || um(t, env, "=C:") != `C:\` {
		t.Fatal("variavel comum perdida")
	}
	for _, c := range []string{"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "CLAUDE_CONFIG_DIR"} {
		um(t, env, c) // exatamente uma
	}
}

func TestAmbienteValores(t *testing.T) {
	l := layout.Novo(`E:\a.exe`)
	env := amb()
	home := filepath.Join(l.Dados, "home")
	casos := map[string]string{
		"CLAUDE_CONFIG_DIR":         l.Perfil,
		"USERPROFILE":               home,
		"HOME":                      home,
		"APPDATA":                   filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":              filepath.Join(home, "AppData", "Local"),
		"TEMP":                      l.Temp,
		"TMP":                       l.Temp,
		"HTTPS_PROXY":               "http://andarilho:tok@127.0.0.1:18777",
		"HTTP_PROXY":                "http://andarilho:tok@127.0.0.1:18777",
		"NO_PROXY":                  "127.0.0.1,localhost",
		"DISABLE_AUTOUPDATER":       "1",
		"CLAUDE_CODE_GIT_BASH_PATH": bash,
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
	}
	for k, v := range casos {
		if got := um(t, env, k); got != v {
			t.Errorf("%s = %q, quero %q", k, got, v)
		}
	}
}

func TestAmbientePathMinimo(t *testing.T) {
	// o PATH herdado traz programas da máquina (VS Code, Java) e pastas do
	// perfil do usuário: nada disso deve sobrar; só Git portátil, home\bin e
	// as pastas essenciais do Windows.
	env := amb(`SystemRoot=C:\Windows`,
		`Path=C:\Users\fulano\AppData\Local\Microsoft\WindowsApps;C:\Program Files\Microsoft VS Code\bin;C:\Windows\System32`)
	path := um(t, env, "PATH")
	for _, mau := range []string{"WindowsApps", "VS Code", `Users\fulano`} {
		if strings.Contains(path, mau) {
			t.Fatalf("PATH ainda tem programa/perfil da máquina (%q): %q", mau, path)
		}
	}
	for _, bom := range []string{`git\cmd`, `C:\Windows\System32`, `E:\Andarilho-dados\home\bin`} {
		if !strings.Contains(path, bom) {
			t.Fatalf("PATH sem %q: %q", bom, path)
		}
	}
	if !strings.HasPrefix(path, `E:\Andarilho-dados\programas\git\cmd`) {
		t.Fatalf("PATH deveria começar pelo Git portátil: %q", path)
	}
}

func TestAmbienteHomePathRedirecionado(t *testing.T) {
	env := amb(`HOMEDRIVE=C:`, `HOMEPATH=\Users\fulano`)
	if got := um(t, env, "HOMEDRIVE"); got != "E:" {
		t.Fatalf("HOMEDRIVE = %q", got)
	}
	if got := um(t, env, "HOMEPATH"); got != `\Andarilho-dados\home` {
		t.Fatalf("HOMEPATH = %q", got)
	}
}

func TestAmbienteDesligaConectoresDaConta(t *testing.T) {
	if got := um(t, amb(), "ENABLE_CLAUDEAI_MCP_SERVERS"); got != "false" {
		t.Fatalf("ENABLE_CLAUDEAI_MCP_SERVERS = %q", got)
	}
}

func TestDentroDoPerfilReal(t *testing.T) {
	casos := []struct {
		exe, perfil string
		quer        bool
	}{
		{`C:\Users\a\Downloads`, `C:\Users\a`, true},
		{`c:\users\A\Downloads\`, `C:\Users\a\`, true},
		{`C:\Users\a`, `C:\Users\a`, true},
		{`C:\Users\ab`, `C:\Users\a`, false},
		{`E:\`, `C:\Users\a`, false},
		{`E:\x`, ``, false},
	}
	for _, c := range casos {
		if got := DentroDoPerfilReal(c.exe, c.perfil); got != c.quer {
			t.Errorf("%q em %q = %v", c.exe, c.perfil, got)
		}
	}
}

func TestCriarPastas(t *testing.T) {
	l := layout.Novo(filepath.Join(t.TempDir(), "a.exe"))
	if err := CriarPastas(l); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"AppData/Roaming", "AppData/Local"} {
		if st, err := os.Stat(filepath.Join(l.Dados, "home", p)); err != nil || !st.IsDir() {
			t.Fatal(p, err)
		}
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("ANDARILHO_TEST_CTRLC") != "" {
		filhoCtrlC()
	}
	if arq := os.Getenv("ANDARILHO_TEST_NETO"); arq != "" {
		filhoComNeto(arq)
	}
	if os.Getenv("ANDARILHO_TEST_DORMIR") != "" {
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
	if v := os.Getenv("ANDARILHO_TEST_EXIT"); v != "" {
		n, _ := strconv.Atoi(v)
		os.Exit(n)
	}
	os.Exit(m.Run())
}

func TestExecutarCodigo(t *testing.T) {
	// Reexecuta o proprio binario de teste, que sai com o codigo pedido.
	env := append(os.Environ(), "ANDARILHO_TEST_EXIT=7")
	cod, err := Executar(os.Args[0], env, t.TempDir(), strings.NewReader(""), io.Discard, io.Discard)
	if err != nil || cod != 7 {
		t.Fatalf("cod=%d err=%v", cod, err)
	}
	cod, err = Executar(filepath.Join(t.TempDir(), "nao-existe.exe"), env, t.TempDir(), nil, io.Discard, io.Discard)
	if err == nil || cod != -1 {
		t.Fatalf("cod=%d err=%v", cod, err)
	}
}

func TestAmbienteRemoveTLSEGit(t *testing.T) { // revisão final, item 3
	env := amb("NODE_TLS_REJECT_UNAUTHORIZED=0", "ssl_cert_file=c.pem", "SSL_CERT_DIR=d",
		"NODE_USE_SYSTEM_CA=1", "Node_Extra_CA_Certs=e.pem", "GIT_SSL_NO_VERIFY=1", "git_dir=X",
		"GIT_CONFIG_GLOBAL=g", "GIT_CONFIG_COUNT=5", "GIT_CONFIG_KEY_4=http.proxy", "GIT_ASKPASS=a.exe",
		"GITHUB_TOKEN=fica", "FOO=bar")
	for _, kv := range env {
		u := strings.ToUpper(kv)
		for _, p := range []string{"NODE_TLS_", "SSL_CERT_", "NODE_USE_SYSTEM_CA", "NODE_EXTRA_CA"} {
			if strings.HasPrefix(u, p) {
				t.Fatalf("sobrou %q", kv)
			}
		}
		if strings.HasPrefix(u, "GIT_") && !strings.HasPrefix(u, "GIT_CONFIG_COUNT=") &&
			!strings.HasPrefix(u, "GIT_CONFIG_KEY_0=") && !strings.HasPrefix(u, "GIT_CONFIG_VALUE_0=") {
			t.Fatalf("sobrou %q", kv)
		}
	}
	if um(t, env, "GITHUB_TOKEN") != "fica" || um(t, env, "FOO") != "bar" {
		t.Fatal("variavel comum perdida")
	}
}

func TestAmbienteGitSemGerenciadorDeCredenciais(t *testing.T) { // revisão final, item 4
	env := amb("GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=credential.helper", "GIT_CONFIG_VALUE_0=manager")
	if um(t, env, "GIT_CONFIG_COUNT") != "1" ||
		um(t, env, "GIT_CONFIG_KEY_0") != "credential.helper" ||
		um(t, env, "GIT_CONFIG_VALUE_0") != "" {
		t.Fatalf("GIT_CONFIG_* = %v %v %v", obter(env, "GIT_CONFIG_COUNT"), obter(env, "GIT_CONFIG_KEY_0"), obter(env, "GIT_CONFIG_VALUE_0"))
	}
}

// filhoComNeto roda no filho: abre um neto que dorme 60 s (sem esperar por
// ele, com stdio próprio para não segurar os pipes do pai), grava o PID do
// neto em arq e sai.
func filhoComNeto(arq string) {
	neto := exec.Command(os.Args[0], "-test.run=^$")
	neto.Env = append(os.Environ(), "ANDARILHO_TEST_NETO=", "ANDARILHO_TEST_DORMIR=1")
	if err := neto.Start(); err != nil {
		os.Exit(3)
	}
	if err := os.WriteFile(arq, []byte(strconv.Itoa(neto.Process.Pid)), 0o644); err != nil {
		os.Exit(4)
	}
	os.Exit(0)
}
