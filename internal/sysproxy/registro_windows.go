package sysproxy

import "golang.org/x/sys/windows/registry"

// Ler le a configuracao de proxy do usuario atual (somente leitura).
func Ler() (Config, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return Config{}, err
	}
	defer k.Close()
	var c Config
	if v, _, err := k.GetIntegerValue("ProxyEnable"); err == nil {
		c.Ativo = v != 0
	}
	c.Servidor, _, _ = k.GetStringValue("ProxyServer")
	c.ScriptPAC, _, _ = k.GetStringValue("AutoConfigURL")
	c.Excecoes, _, _ = k.GetStringValue("ProxyOverride")
	return c, nil
}
