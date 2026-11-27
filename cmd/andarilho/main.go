package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rvneves/andarilho/internal/app"
	"github.com/rvneves/andarilho/internal/config"
	"github.com/rvneves/andarilho/internal/idioma"
	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/versao"
)

// modoPadrao é o modo padrão do build quando nenhuma flag pede execução.
// "gui" (default) abre a tela; o build "apenas modo texto" é compilado com
// -ldflags "-X main.modoPadrao=texto" (e sem -H=windowsgui), abrindo direto
// o fluxo de console.
var modoPadrao = "gui"

// idiomaCmd resolve o idioma dos textos do cmd com a mesma precedência do
// restante (flag > config > SO). Lê o config pela pasta do exe, quando ela é
// conhecida (exeOK); senão fica em flag > SO.
func idiomaCmd(flagIdioma, exe string, exeOK bool, detectar func() idioma.Idioma) idioma.Idioma {
	cfgIdioma := ""
	if exeOK {
		if c, ok, _ := config.Ler(layout.Novo(exe).Config); ok {
			cfgIdioma = c.Idioma
		}
	}
	return idioma.Resolver(flagIdioma, cfgIdioma, detectar)
}

func main() {
	var o app.Opcoes
	args := os.Args[1:]
	var versaoPedida, ajudaPedida, rodarPedido bool
	var desconhecida string // primeira opção inválida (vazio = nenhuma)
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--versao" || a == "-v":
			versaoPedida = true
		case a == "--ajuda" || a == "-h" || a == "/?":
			ajudaPedida = true
		case a == "--rodar": // escondida: a GUI usa para abrir o fluxo de console
			rodarPedido = true
		case a == "--debug":
			o.Debug = true
		case a == "--manter-log":
			o.ManterLog = true
		case a == "--sem-token": // escondida: comparação no teste manual (Ruling R8)
			o.SemToken = true
		case strings.HasPrefix(a, "--idioma="):
			o.Idioma = strings.TrimPrefix(a, "--idioma=")
		case a == "--idioma":
			if i+1 < len(args) {
				i++
				o.Idioma = args[i]
			}
		default:
			if desconhecida == "" {
				desconhecida = a
			}
		}
	}

	// --versao não depende de idioma: responde cedo (preserva o curto-circuito
	// antigo mesmo com argumentos extras).
	if versaoPedida {
		fmt.Println(versao.Texto())
		return
	}

	// --idioma com valor inválido é opção desconhecida (mensagem de uso).
	if o.Idioma != "" && !idioma.Valida(o.Idioma) {
		if desconhecida == "" {
			desconhecida = "--idioma=" + o.Idioma
		}
		o.Idioma = ""
	}

	// Pasta do exe: necessária para a sessão e para o idioma config-aware.
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}

	// Idioma dos textos do cmd: flag > config (quando o exe é conhecido) > SO,
	// igual a Rodar/DepsReais.
	id := idiomaCmd(o.Idioma, exe, err == nil, idioma.Detectar)
	t := app.Catalogo(id)

	if desconhecida != "" {
		fmt.Fprintf(os.Stderr, t.MsgOpcaoDesconhecida, desconhecida)
		os.Exit(app.SaidaErro)
	}
	if ajudaPedida {
		fmt.Print(app.Ajuda(id))
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, t.MsgSemPastaDoExe, err)
		os.Exit(app.SaidaErro)
	}

	// Sem flags de execução: abre a tela gráfica (build gui) ou o console
	// direto (build "apenas modo texto").
	if decidirModo(o, rodarPedido, false, false, modoPadrao == "texto") == ModoGUI {
		os.Exit(abrirJanela(exe, o, id))
	}

	// Modo console (inclui o filho --rodar aberto pela GUI): garante que o
	// texto e o teclado funcionem no console novo de um exe GUI.
	garantirConsole(layout.Novo(exe))

	cod := app.Rodar(context.Background(), app.DepsReais(exe, o))
	if cod != app.SaidaOK {
		// aberto com duplo clique, a janela fecharia antes de dar para ler
		fmt.Println(t.MsgEnterParaFechar)
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(cod)
}
