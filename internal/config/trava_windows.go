//go:build windows

package config

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Travar abre o arquivo de trava sem compartilhamento e com
// FILE_FLAG_DELETE_ON_CLOSE. Enquanto o handle estiver aberto, outra instancia
// recebe ErrJaAberto. Se o processo morrer, o Windows fecha o handle e apaga o arquivo.
func Travar(caminho string) (liberar func(), err error) {
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(caminho)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, // sem compartilhamento
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_DELETE_ON_CLOSE,
		0)
	if err != nil {
		// ACCESS_DENIED: arquivo com delete pendente de outra instancia.
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil, ErrJaAberto
		}
		return nil, err
	}
	var feito bool
	return func() {
		if !feito {
			feito = true
			windows.CloseHandle(h)
		}
	}, nil
}
