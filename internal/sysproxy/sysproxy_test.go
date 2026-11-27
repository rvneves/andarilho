package sysproxy

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func pac(script string) func(string) (string, error) {
	return func(string) (string, error) { return script, nil }
}

func TestServidorSimples(t *testing.T) {
	c := Config{Ativo: true, Servidor: "proxy.local:3128"}
	s, err := ServidorPara(c, "https://api.anthropic.com/x", nil)
	if err != nil || s != "proxy.local:3128" {
		t.Fatalf("got %q, %v", s, err)
	}
	s, _ = ServidorPara(Config{Ativo: false, Servidor: "a:1"}, "https://x.com/", nil)
	if s != "" {
		t.Fatalf("inativo deveria ser direto, got %q", s)
	}
}

func TestServidorPrefixoEsquema(t *testing.T) {
	c := Config{Ativo: true, Servidor: "http://p:80/"}
	s, err := ServidorPara(c, "https://x.com/", nil)
	if err != nil || s != "p:80" {
		t.Fatalf("got %q, %v", s, err)
	}
}

func TestServidorPorProtocolo(t *testing.T) {
	c := Config{Ativo: true, Servidor: "http=a:1;https=b:2"}
	s, _ := ServidorPara(c, "https://x.com/", nil)
	if s != "b:2" {
		t.Fatalf("https: %q", s)
	}
	s, _ = ServidorPara(c, "http://x.com/", nil)
	if s != "a:1" {
		t.Fatalf("http: %q", s)
	}
	c = Config{Ativo: true, Servidor: "http=a:1"}
	s, _ = ServidorPara(c, "https://x.com/", nil)
	if s != "a:1" {
		t.Fatalf("fallback http: %q", s)
	}
	c = Config{Ativo: true, Servidor: "ftp=f:1;p:9"}
	s, _ = ServidorPara(c, "https://x.com/", nil)
	if s != "p:9" {
		t.Fatalf("bare: %q", s)
	}
}

func TestServidorSocksNaoSuportado(t *testing.T) {
	c := Config{Ativo: true, Servidor: "socks=s:1080"}
	s, err := ServidorPara(c, "https://x.com/", nil)
	if s != "" || err == nil || !strings.Contains(strings.ToLower(err.Error()), "socks") {
		t.Fatalf("got %q, %v", s, err)
	}
}

func TestExcecoes(t *testing.T) {
	c := Config{Ativo: true, Servidor: "p:1", Excecoes: "*.corp.com;10.*;<local>;exato.com"}
	casos := map[string]string{
		"https://app.corp.com/x": "",
		"http://10.1.2.3/":       "",
		"http://intranet/":       "",
		"https://exato.com:8443": "",
		"https://outro.com/":     "p:1",
		"https://corp.com/":      "p:1",
	}
	for u, want := range casos {
		got, err := ServidorPara(c, u, nil)
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", u, got, err, want)
		}
	}
}

func TestPACProxy(t *testing.T) {
	c := Config{ScriptPAC: "http://pac/wpad.dat"}
	s, err := ServidorPara(c, "https://x.com/", pac(`function FindProxyForURL(u,h){return "PROXY p:8080; DIRECT";}`))
	if err != nil || s != "p:8080" {
		t.Fatalf("got %q, %v", s, err)
	}
}

func TestPACDiretoESocksPula(t *testing.T) {
	c := Config{ScriptPAC: "x"}
	s, err := ServidorPara(c, "https://x.com/", pac(`function FindProxyForURL(u,h){return "DIRECT";}`))
	if err != nil || s != "" {
		t.Fatalf("direct: %q, %v", s, err)
	}
	s, err = ServidorPara(c, "https://x.com/", pac(`function FindProxyForURL(u,h){return "SOCKS5 s:1; HTTPS q:443";}`))
	if err != nil || s != "q:443" {
		t.Fatalf("socks skip: %q, %v", s, err)
	}
}

func TestPACHelpers(t *testing.T) {
	c := Config{ScriptPAC: "x"}
	script := `function FindProxyForURL(u,h){
	  if (isPlainHostName(h)) return "DIRECT";
	  if (shExpMatch(h,"*.int.com") || dnsDomainIs(h,".lan")) return "DIRECT";
	  if (isInNet("10.1.2.3","10.0.0.0","255.0.0.0")) return "PROXY in:1";
	  return "PROXY out:2";
	}`
	for u, want := range map[string]string{
		"http://intra/": "", "http://a.int.com/": "", "http://b.lan/": "", "http://x.com/": "in:1",
	} {
		got, err := ServidorPara(c, u, pac(script))
		if err != nil || got != want {
			t.Errorf("%s: %q, %v want %q", u, got, err, want)
		}
	}
}

func TestPACInvalido(t *testing.T) {
	c := Config{ScriptPAC: "x"}
	for _, sc := range []string{
		`isto nao e js {{{`,
		`var x = 1;`,
		`function FindProxyForURL(u,h){ throw new Error("boom"); }`,
		`function FindProxyForURL(u,h){ return 42; }`,
	} {
		if _, err := ServidorPara(c, "https://x.com/", pac(sc)); err == nil {
			t.Errorf("esperava erro para %q", sc)
		}
	}
	if _, err := ServidorPara(c, "https://x.com/", func(string) (string, error) { return "", errors.New("rede") }); err == nil {
		t.Error("erro de busca deveria propagar")
	}
	if _, err := ServidorPara(c, "https://x.com/", nil); err == nil {
		t.Error("sem buscarPAC deveria dar erro")
	}
	grande := strings.Repeat("a", maxPAC+1)
	if _, err := ServidorPara(c, "https://x.com/", pac(grande)); err == nil {
		t.Error("script grande demais deveria dar erro")
	}
}

func TestPACTimeout(t *testing.T) {
	c := Config{ScriptPAC: "x"}
	ini := time.Now()
	_, err := ServidorPara(c, "https://x.com/", pac(`function FindProxyForURL(u,h){ while(true){} }`))
	if err == nil {
		t.Fatal("esperava erro de timeout")
	}
	if d := time.Since(ini); d > 6*time.Second {
		t.Fatalf("demorou %v", d)
	}
}
