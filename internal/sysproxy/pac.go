package sysproxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/dop251/goja"
)

const (
	maxPAC     = 1 << 20
	timeoutPAC = 2 * time.Second
)

func avaliarPAC(script, rawURL, host string) (res string, err error) {
	if len(script) > maxPAC {
		return "", errors.New("script PAC grande demais")
	}
	defer func() {
		if r := recover(); r != nil {
			res, err = "", fmt.Errorf("PAC: %v", r)
		}
	}()
	vm := goja.New()
	registrarAuxiliares(vm)
	timer := time.AfterFunc(timeoutPAC, func() { vm.Interrupt("tempo esgotado") })
	defer timer.Stop()

	if _, err := vm.RunString(script); err != nil {
		return "", fmt.Errorf("PAC invalido: %w", err)
	}
	fn, ok := goja.AssertFunction(vm.Get("FindProxyForURL"))
	if !ok {
		return "", errors.New("PAC sem FindProxyForURL")
	}
	v, err := fn(goja.Undefined(), vm.ToValue(rawURL), vm.ToValue(host))
	if err != nil {
		return "", fmt.Errorf("PAC falhou: %w", err)
	}
	s, ok := v.Export().(string)
	if !ok {
		return "", errors.New("PAC nao devolveu texto")
	}
	return interpretarPAC(s)
}

func interpretarPAC(s string) (string, error) {
	vistos := 0
	for _, e := range strings.Split(s, ";") {
		f := strings.Fields(e)
		if len(f) == 0 {
			continue
		}
		vistos++
		switch strings.ToUpper(f[0]) {
		case "DIRECT":
			return "", nil
		case "PROXY", "HTTPS", "HTTP":
			if len(f) >= 2 {
				return limparServidor(f[1]), nil
			}
		}
	}
	if vistos == 0 {
		return "", errors.New("PAC devolveu resultado vazio")
	}
	return "", errors.New("PAC so ofereceu proxies nao suportados (SOCKS)")
}

func resolver(host string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return ""
	}
	for _, ip := range ips {
		if v4 := ip.IP.To4(); v4 != nil {
			return v4.String()
		}
	}
	return ""
}

func meuIP() string {
	c, err := net.DialTimeout("udp4", "192.0.2.1:9", 200*time.Millisecond)
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return a.IP.String()
	}
	return "127.0.0.1"
}

func glob(padrao, s string) bool {
	re := "^" + strings.ReplaceAll(regexp.QuoteMeta(padrao), `\*`, ".*") + "$"
	re = strings.ReplaceAll(re, `\?`, ".")
	ok, _ := regexp.MatchString(re, s)
	return ok
}

func registrarAuxiliares(vm *goja.Runtime) {
	set := func(nome string, f any) { _ = vm.Set(nome, f) }
	set("dnsResolve", func(h string) string { return resolver(h) })
	set("isResolvable", func(h string) bool { return resolver(h) != "" })
	set("myIpAddress", meuIP)
	set("isPlainHostName", func(h string) bool { return !strings.Contains(h, ".") })
	set("dnsDomainIs", func(h, d string) bool {
		return strings.HasSuffix(strings.ToLower(h), strings.ToLower(d))
	})
	set("localHostOrDomainIs", func(h, hd string) bool {
		h, hd = strings.ToLower(h), strings.ToLower(hd)
		return h == hd || (!strings.Contains(h, ".") && strings.HasPrefix(hd, h+"."))
	})
	set("dnsDomainLevels", func(h string) int { return strings.Count(h, ".") })
	set("shExpMatch", func(s, p string) bool { return glob(p, s) })
	set("isInNet", func(h, rede, mascara string) bool {
		ip := net.ParseIP(h)
		if ip == nil {
			if ip = net.ParseIP(resolver(h)); ip == nil {
				return false
			}
		}
		ip, n, m := ip.To4(), net.ParseIP(rede).To4(), net.ParseIP(mascara).To4()
		if ip == nil || n == nil || m == nil {
			return false
		}
		for i := 0; i < 4; i++ {
			if ip[i]&m[i] != n[i]&m[i] {
				return false
			}
		}
		return true
	})
}
