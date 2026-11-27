package layout

import "golang.org/x/sys/windows"

// TipoUnidade devolve o GetDriveType da raiz (ex.: `E:\`).
func TipoUnidade(raiz string) uint32 {
	p, err := windows.UTF16PtrFromString(raiz)
	if err != nil {
		return windows.DRIVE_UNKNOWN
	}
	return windows.GetDriveType(p)
}
