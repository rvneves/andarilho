// Package sysproxy le a configuracao de proxy do Windows (WinINET) e decide
// qual servidor usar para uma URL, inclusive via script PAC.
//
// Fora do escopo da v1: a deteccao automatica (AutoDetect/WPAD).
package sysproxy

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Config espelha HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings.
type Config struct {
	Ativo     bool   // ProxyEnable
	Servidor  string // ProxyServer
	ScriptPAC string // AutoConfigURL
	Excecoes  string // ProxyOverride
}

// ServidorPara devolve "host:porta" do proxy a usar para rawURL, ou "" para
// conexao direta. buscarPAC baixa o conteudo do script PAC a partir da URL.
func ServidorPara(c Config, rawURL string, buscarPAC func(string) (string, error)) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("url invalida: %w", err)
	}
	host := strings.ToLower(u.Hostname())

	if c.ScriptPAC != "" {
		if buscarPAC == nil {
			return "", errors.New("PAC configurado mas sem funcao para baixa-lo")
		}
		script, err := buscarPAC(c.ScriptPAC)
		if err != nil {
			return "", fmt.Errorf("baixando PAC: %w", err)
		}
		return avaliarPAC(script, rawURL, host)
	}

	if !c.Ativo || strings.TrimSpace(c.Servidor) == "" {
		return "", nil
	}
	if excecao(c.Excecoes, host) {
		return "", nil
	}
	return escolherServidor(c.Servidor, u.Scheme)
}

func escolherServidor(spec, esquema string) (string, error) {
	porProto := map[string]string{}
	simples := ""
	for _, parte := range strings.Split(spec, ";") {
		parte = strings.TrimSpace(parte)
		if parte == "" {
			continue
		}
		if i := strings.Index(parte, "="); i > 0 && !strings.Contains(parte[:i], "/") {
			porProto[strings.ToLower(parte[:i])] = limparServidor(parte[i+1:])
		} else if simples == "" {
			simples = limparServidor(parte)
		}
	}
	if len(porProto) == 0 {
		return simples, nil
	}
	if s := porProto[strings.ToLower(esquema)]; s != "" {
		return s, nil
	}
	if s := porProto["http"]; s != "" {
		return s, nil
	}
	if s := porProto["https"]; s != "" {
		return s, nil
	}
	if simples != "" {
		return simples, nil
	}
	if porProto["socks"] != "" {
		return "", errors.New("proxy SOCKS nao e suportado nesta versao")
	}
	return "", nil
}

func limparServidor(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	return strings.TrimRight(s, "/")
}

// excecao diz se host casa com a lista ProxyOverride.
func excecao(lista, host string) bool {
	for _, p := range strings.Split(lista, ";") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if p == "<local>" {
			if !strings.Contains(host, ".") {
				return true
			}
			continue
		}
		p = limparServidor(p)
		re := "^" + strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, ".*") + "$"
		if ok, _ := regexp.MatchString(re, host); ok {
			return true
		}
	}
	return false
}
