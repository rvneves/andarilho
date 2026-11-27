package tor

import (
	"strings"
	"testing"
)

func TestTorrcComObfs4TemBridgeEPlugin(t *testing.T) {
	txt := Torrc(Config{Transporte: "obfs4", Pontes: []string{"obfs4 1.2.3.4:443 CERT=abc"},
		DataDir: `C:\d`, GeoIP: `C:\g`}, `C:\lyrebird.exe`, `C:\snow.exe`)
	for _, s := range []string{"SocksPort auto", "ClientTransportPlugin obfs4", "lyrebird.exe",
		"Bridge obfs4 1.2.3.4:443", "UseBridges 1"} {
		if !strings.Contains(txt, s) {
			t.Errorf("torrc sem %q:\n%s", s, txt)
		}
	}
}

func TestTorrcDiretoSemBridge(t *testing.T) {
	txt := Torrc(Config{Transporte: "direto", DataDir: `C:\d`, GeoIP: `C:\g`}, "", "")
	if strings.Contains(txt, "UseBridges") || strings.Contains(txt, "Bridge ") {
		t.Fatalf("direto nao usa pontes:\n%s", txt)
	}
}

func TestTorrcSocksPortAuto(t *testing.T) {
	txt := Torrc(Config{Transporte: "direto", DataDir: `C:\d`, GeoIP: `C:\g`}, "", "")
	if !strings.Contains(txt, "SocksPort auto") {
		t.Fatalf("torrc deveria pedir SocksPort auto (Tor escolhe e informa a porta):\n%s", txt)
	}
}

func TestPortaDoListener(t *testing.T) {
	linha := "Nov 26 [notice] Opened Socks listener connection (ready) on 127.0.0.1:51015"
	if p := PortaDoListener(linha); p != "127.0.0.1:51015" {
		t.Fatalf("esperava 127.0.0.1:51015, veio %q", p)
	}
	if p := PortaDoListener("Nov 26 [notice] Bootstrapped 100% (done): Done"); p != "" {
		t.Fatalf("linha sem listener deveria dar vazio, veio %q", p)
	}
}

func TestEstadoBootstrap(t *testing.T) {
	p, e := EstadoBootstrap("Nov 26 20:30:05.000 [notice] Bootstrapped 100% (done): Done")
	if p != 100 || e {
		t.Fatalf("p=%d e=%v", p, e)
	}
	if p, _ := EstadoBootstrap("[notice] Opening Socks listener"); p != -1 {
		t.Fatalf("linha sem bootstrap deveria dar -1, veio %d", p)
	}
	if _, e := EstadoBootstrap("Nov 26 [err] Could not bind to 127.0.0.1:9050"); !e {
		t.Fatal("linha [err] deveria marcar erro")
	}
}
