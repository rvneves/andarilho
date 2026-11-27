package main

import (
	"fmt"
	"os"
	"testing"
)

func TestTravarGUISegunda(t *testing.T) {
	// nome único para não colidir com uma instância real da GUI aberta.
	nome := fmt.Sprintf(`Local\Andarilho-GUI-test-%d`, os.Getpid())
	liberar, ja := travarMutex(nome)
	if ja {
		t.Fatal("primeira nao devia estar aberta")
	}
	defer liberar()
	liberar2, ja2 := travarMutex(nome)
	if !ja2 {
		t.Fatal("segunda devia ver a trava")
	}
	liberar2()
}
