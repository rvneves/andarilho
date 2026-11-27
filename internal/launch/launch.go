// Package launch monta o ambiente isolado e executa o Claude Code.
package launch

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rvneves/andarilho/internal/layout"
)

// chave devolve o nome da variavel de "NOME=valor". Entradas como
// "=C:=C:\x" (pasta corrente por unidade, no Windows) tem o nome comecando
// em "=", por isso a busca do segundo "=" comeca no indice 1.
func chave(kv string) string {
	if len(kv) == 0 {
		return ""
	}
	i := strings.Index(kv[1:], "=")
	if i < 0 {
		return kv
	}
	return kv[:i+1]
}

// herdadaProibida diz se a variavel herdada deve ser descartada (nome em
// maiusculas): proxies, credenciais/config do Claude, opcoes do Node, tudo
// o que muda a conferencia de certificados TLS (uma maquina hostil poderia
// desligar a verificacao ou acrescentar uma CA propria) e todas as GIT_*
// (GIT_SSL_NO_VERIFY, GIT_CONFIG_*, GIT_ASKPASS, GIT_DIR...); as GIT_* que
// valem sao as nossas, definidas em Ambiente.
func herdadaProibida(nome string) bool {
	return strings.HasSuffix(nome, "_PROXY") ||
		strings.HasPrefix(nome, "ANTHROPIC_") ||
		strings.HasPrefix(nome, "CLAUDE_") ||
		strings.HasPrefix(nome, "GIT_") ||
		strings.HasPrefix(nome, "SSL_CERT_") || // SSL_CERT_FILE, SSL_CERT_DIR
		nome == "CLAUDECODE" ||
		nome == "NODE_OPTIONS" ||
		nome == "NODE_EXTRA_CA_CERTS" ||
		nome == "NODE_TLS_REJECT_UNAUTHORIZED" ||
		nome == "NODE_USE_SYSTEM_CA"
}

// Ambiente parte de base (ambiente atual) e devolve o ambiente do Claude Code.
// Chaves do Windows nao diferenciam maiusculas, entao a comparacao e
// case-insensitive e nenhuma chave duplicada por caixa sobrevive.
// A pasta cmd do PortableGit vem de bash (...\git\bin\bash.exe): o pai do pai
// mais "cmd" (equivale a baixar.GitCmdDir(l.Programas)). proxyURL pode ter
// credenciais: nunca logar o resultado.
// CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 e ligado de proposito (menos
// telemetria e trafego em redes hostis).
//
// GIT_CONFIG_COUNT/KEY_0/VALUE_0 definem credential.helper="" para todo git
// rodado pelo Claude Code: o etc/gitconfig do PortableGit traz
// helper=helper-selector (Git Credential Manager), que guardaria a senha/token do git push no Gerenciador de
// Credenciais do Windows da maquina publica (fora da pasta do Andarilho e
// fora do cofre). Um valor vazio zera a lista de helpers ja lida dos
// arquivos de config, entao nenhum helper roda e nada e gravado na maquina.
func Ambiente(l layout.Layout, proxyURL, bash string, base []string) []string {
	home := filepath.Join(l.Dados, "home")
	gitCmd := filepath.Join(filepath.Dir(filepath.Dir(bash)), "cmd")
	// HOMEDRIVE+HOMEPATH tambem apontam para o home isolado: algumas
	// ferramentas montam a pasta do usuario por eles, nao por USERPROFILE.
	homeDrive := filepath.VolumeName(home)
	homePath := strings.TrimPrefix(home, homeDrive)

	definidas := [][2]string{
		{"CLAUDE_CONFIG_DIR", l.Perfil},
		{"USERPROFILE", home},
		{"HOME", home},
		{"HOMEDRIVE", homeDrive},
		{"HOMEPATH", homePath},
		{"APPDATA", filepath.Join(home, "AppData", "Roaming")},
		{"LOCALAPPDATA", filepath.Join(home, "AppData", "Local")},
		{"TEMP", l.Temp},
		{"TMP", l.Temp},
		{"HTTPS_PROXY", proxyURL},
		{"HTTP_PROXY", proxyURL},
		{"NO_PROXY", "127.0.0.1,localhost"},
		{"DISABLE_AUTOUPDATER", "1"},
		{"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "1"},
		// nao carrega os conectores (MCP) da conta claude.ai: numa maquina
		// nao confiavel, nao expoe Drive/Docs etc.
		{"ENABLE_CLAUDEAI_MCP_SERVERS", "false"},
		{"CLAUDE_CODE_GIT_BASH_PATH", bash},
		{"GIT_CONFIG_COUNT", "1"},
		{"GIT_CONFIG_KEY_0", "credential.helper"},
		{"GIT_CONFIG_VALUE_0", ""},
	}
	nossas := map[string]bool{"PATH": true}
	for _, d := range definidas {
		nossas[d[0]] = true
	}

	sysRoot := `C:\Windows`
	var env []string
	for _, kv := range base {
		nome := strings.ToUpper(chave(kv))
		if nome == "PATH" {
			continue // PATH herdado e descartado: montamos um minimo
		}
		if nome == "SYSTEMROOT" || nome == "WINDIR" {
			if v := kv[len(nome)+1:]; v != "" {
				sysRoot = v
			}
		}
		if herdadaProibida(nome) || nossas[nome] {
			continue
		}
		env = append(env, kv)
	}
	for _, d := range definidas {
		env = append(env, d[0]+"="+d[1])
	}
	// PATH minimo: Git portatil, home\bin e so as pastas essenciais do
	// Windows. Fora ficam os programas de terceiros e as pastas dentro do
	// perfil do usuario da maquina (isolamento; evita rastro e uso de
	// ferramentas da maquina).
	minimo := []string{
		gitCmd,
		filepath.Join(home, "bin"),
		filepath.Join(sysRoot, "System32"),
		sysRoot,
		filepath.Join(sysRoot, "System32", "Wbem"),
		filepath.Join(sysRoot, "System32", "WindowsPowerShell", "v1.0"),
	}
	return append(env, "PATH="+strings.Join(minimo, ";"))
}

// CriarPastas cria Dados\home e suas AppData\Roaming e AppData\Local.
func CriarPastas(l layout.Layout) error {
	home := filepath.Join(l.Dados, "home")
	for _, p := range []string{
		filepath.Join(home, "AppData", "Roaming"),
		filepath.Join(home, "AppData", "Local"),
	} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// DentroDoPerfilReal diz se exeDir esta no perfil real do usuario (ou e ele),
// sem diferenciar maiusculas e respeitando limite de pasta ("C:\Users\ab" nao
// esta em "C:\Users\a"). perfilReal vem de os.UserHomeDir no chamador.
func DentroDoPerfilReal(exeDir, perfilReal string) bool {
	if perfilReal == "" || exeDir == "" {
		return false
	}
	p := strings.ToLower(filepath.Clean(perfilReal))
	e := strings.ToLower(filepath.Clean(exeDir))
	if e == p {
		return true
	}
	if !strings.HasSuffix(p, `\`) {
		p += `\`
	}
	return strings.HasPrefix(e, p)
}

// Executar roda exe (com args opcionais) em dir com o ambiente amb e devolve o
// codigo de saida; saida diferente de zero nao e erro. Falha ao iniciar:
// -1 e o erro. No Windows o console entrega Ctrl+C ao filho e ao Andarilho;
// enquanto o filho roda o Andarilho segura o Ctrl+C (SegurarCtrlC; so o
// filho reage) e solta so o que ele mesmo segurou ao terminar.
// O filho roda num Job Object: quando ele termina, os descendentes que
// sobraram sao encerrados antes de Executar voltar (e, portanto, antes de o
// perfil ir para o cofre).
func Executar(exe string, amb []string, dir string, stdin io.Reader, stdout, stderr io.Writer, args ...string) (int, error) {
	cmd := exec.Command(exe, args...)
	cmd.Env = amb
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr

	defer SegurarCtrlC()()

	fecharJob, err := iniciarNoJob(cmd)
	if err != nil {
		return -1, err
	}
	err = cmd.Wait()
	fecharJob() // mata o que o filho deixou rodando (job_windows.go)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}
