package dao

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
)

// configClientes espelha apenas o que precisamos do config.json do Xray e do
// V2Ray. Funciona com vmess, vless e trojan (todos usam clients[].id +
// clients[].email).
type configClientes struct {
	Inbounds []struct {
		Settings struct {
			Clients []clienteProxy `json:"clients"`
		} `json:"settings"`
	} `json:"inbounds"`
}

type clienteProxy struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// ConfigsXray são os locais padrão do config.json do Xray no Linux. É uma var
// para os testes poderem trocar os caminhos.
var ConfigsXray = []string{
	"/usr/local/etc/xray/config.json",
	"/etc/xray/config.json",
	"/opt/xray/config.json",
}

// ConfigsV2Ray são os locais padrão do config.json do V2Ray, que tem o mesmo
// formato de clientes.
var ConfigsV2Ray = []string{
	"/etc/v2ray/config.json",
	"/usr/local/etc/v2ray/config.json",
}

// IsUUIDFormat retorna true se s tem o formato xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx (36 chars).
func IsUUIDFormat(s string) bool {
	return len(s) == 36 && s[8] == '-' && s[13] == '-' && s[18] == '-' && s[23] == '-'
}

// xrayConfigAPI espelha as seções necessárias para descobrir a porta da API gRPC.
type xrayConfigAPI struct {
	API struct {
		Tag string `json:"tag"`
	} `json:"api"`
	Inbounds []struct {
		Tag      string `json:"tag"`
		Port     int    `json:"port"`
		Protocol string `json:"protocol"`
	} `json:"inbounds"`
}

// ResolveXrayAPIAddr lê o config.json do Xray e retorna o endereço da API gRPC
// no formato "127.0.0.1:<porta>". Procura o inbound cuja tag corresponde à tag
// definida na seção "api" (padrão: "api"). Retorna "" se não encontrado.
func ResolveXrayAPIAddr() string {
	for _, path := range ConfigsXray {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var cfg xrayConfigAPI
		if err := json.Unmarshal(data, &cfg); err != nil {
			continue
		}
		apiTag := cfg.API.Tag
		if apiTag == "" {
			apiTag = "api"
		}
		for _, inbound := range cfg.Inbounds {
			if inbound.Tag == apiTag && inbound.Port > 0 {
				return fmt.Sprintf("127.0.0.1:%d", inbound.Port)
			}
		}
	}
	return ""
}

// clientesDoProxy devolve os clientes dos configs do Xray e do V2Ray. ilegivel
// é true se algum config existe mas não deu para ler.
func clientesDoProxy() (clientes []clienteProxy, ilegivel bool) {
	for _, path := range append(append([]string{}, ConfigsXray...), ConfigsV2Ray...) {
		data, err := os.ReadFile(path)
		if err != nil {
			ilegivel = ilegivel || !errors.Is(err, os.ErrNotExist)
			continue
		}
		var cfg configClientes
		if err := json.Unmarshal(data, &cfg); err != nil {
			log.Printf("[validade] %s: %v", path, err)
			ilegivel = true
			continue
		}
		for _, inbound := range cfg.Inbounds {
			clientes = append(clientes, inbound.Settings.Clients...)
		}
	}
	return clientes, ilegivel
}

// ResolveUUID devolve o login (campo email) do UUID nos configs do Xray e do
// V2Ray. Devolve ("", false) se não encontrar.
func ResolveUUID(uuid string) (string, bool) {
	if !IsUUIDFormat(uuid) {
		return "", false
	}
	clientes, _ := clientesDoProxy()
	for _, c := range clientes {
		if strings.EqualFold(c.ID, uuid) && c.Email != "" {
			return c.Email, true
		}
	}
	return "", false
}

// clienteDoProxy diz se o nome é de um cliente do Xray ou do V2Ray, pelo UUID
// ou pelo email. Com um config ilegível não dá para negar, e a resposta é true.
func clienteDoProxy(nome string) bool {
	if nome == "" {
		return false
	}
	clientes, ilegivel := clientesDoProxy()
	for _, c := range clientes {
		if c.Email == nome || strings.EqualFold(c.ID, nome) {
			return true
		}
	}
	return ilegivel
}
