package tor

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"testing/fstest"
)

func sha(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func TestExtrairColocaEConfere(t *testing.T) {
	fsys := fstest.MapFS{
		"bin/tor.exe": {Data: []byte("fake-tor")},
		"bin/geoip":   {Data: []byte("g")},
	}
	somas := map[string]string{"tor.exe": sha([]byte("fake-tor")), "geoip": sha([]byte("g"))}
	dir := t.TempDir()
	b, err := Extrair(fsys, dir, somas)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(b.Tor); e != nil {
		t.Fatal("tor.exe nao extraido")
	}
	if _, err := Extrair(fsys, dir, somas); err != nil {
		t.Fatal("segunda chamada (idempotente) falhou:", err)
	}
}

func TestExtrairRecusaHashErrado(t *testing.T) {
	fsys := fstest.MapFS{"bin/tor.exe": {Data: []byte("adulterado")}}
	somas := map[string]string{"tor.exe": sha([]byte("original"))}
	if _, err := Extrair(fsys, t.TempDir(), somas); err == nil {
		t.Fatal("deveria recusar binario com hash diferente")
	}
}
