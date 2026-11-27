package main

import "golang.org/x/sys/windows"

// travarGUI cria um mutex nomeado para a instância da janela gráfica, separado
// da trava do console (andarilho.lock, que fica com o filho --rodar). jaAberta
// é true se outra janela já segura o mutex; liberar fecha o handle desta.
func travarGUI() (liberar func(), jaAberta bool) {
	return travarMutex(`Local\Andarilho-GUI`)
}

// travarMutex cria um mutex nomeado; separado de travarGUI para os testes
// usarem um nome único (sem colidir com uma instância real da GUI).
func travarMutex(nomeStr string) (liberar func(), jaAberta bool) {
	nome, _ := windows.UTF16PtrFromString(nomeStr)
	h, err := windows.CreateMutex(nil, false, nome)
	ja := err == windows.ERROR_ALREADY_EXISTS
	liberar = func() {
		if h != 0 {
			windows.CloseHandle(h)
		}
	}
	return liberar, ja
}
