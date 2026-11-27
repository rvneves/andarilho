package cofre

import "golang.org/x/sys/windows"

// renomear troca o cofre antigo pelo novo. MOVEFILE_WRITE_THROUGH faz o
// MoveFileEx só voltar depois que a troca chegou ao disco: em pendrive
// FAT32/exFAT com cache de escrita, sem isso a entrada de diretório pode
// ainda não estar gravada quando Fechar começa a apagar a pasta.
func renomear(de, para string) error {
	pde, err := windows.UTF16PtrFromString(de)
	if err != nil {
		return err
	}
	ppara, err := windows.UTF16PtrFromString(para)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(pde, ppara, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
