package layout

import "testing"

func TestNovoRaizDeUnidade(t *testing.T) {
	l := Novo(`E:\andarilho.exe`)
	if l.ExeDir != `E:\` {
		t.Fatalf("ExeDir = %q", l.ExeDir)
	}
	if l.Dados != `E:\Andarilho-dados` {
		t.Fatalf("Dados = %q", l.Dados)
	}
	if l.Trabalho != `E:\Andarilho-trabalho` || l.Perfil != `E:\Andarilho-dados\perfil` ||
		l.Cofre != `E:\Andarilho-dados\perfil.cofre` || l.Config != `E:\Andarilho-dados\config.json` ||
		l.Trava != `E:\Andarilho-dados\andarilho.lock` || l.Temp != `E:\Andarilho-dados\temp` ||
		l.Programas != `E:\Andarilho-dados\programas` {
		t.Fatalf("layout inesperado: %+v", l)
	}
}

func TestNovoCaminhoComEspacoEAcento(t *testing.T) {
	l := Novo(`C:\Usuários\Lan House\a.exe`)
	if l.ExeDir != `C:\Usuários\Lan House` {
		t.Fatalf("ExeDir = %q", l.ExeDir)
	}
	if l.Dados != `C:\Usuários\Lan House\Andarilho-dados` {
		t.Fatalf("Dados = %q", l.Dados)
	}
}

func TestDetectarLocal(t *testing.T) {
	var raiz string
	fake := func(tipo uint32) func(string) uint32 {
		return func(r string) uint32 { raiz = r; return tipo }
	}
	if got := DetectarLocal(`E:\`, fake(2)); got != LocalPendrive {
		t.Fatalf("got %v", got)
	}
	if raiz != `E:\` {
		t.Fatalf("raiz = %q", raiz)
	}
	if got := DetectarLocal(`C:\Users\x`, fake(3)); got != LocalDisco {
		t.Fatalf("got %v", got)
	}
	if raiz != `C:\` {
		t.Fatalf("raiz = %q", raiz)
	}
}
