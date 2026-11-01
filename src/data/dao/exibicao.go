package dao

import (
	"encoding/json"
	"os"
	"time"
)

// ArquivoExibicao é o arquivo do SSHorizon com a data que o cliente deve ver.
// É uma var para os testes poderem trocar o caminho.
var ArquivoExibicao = "/opt/sshorizon/exibicao.json"

type registroExibicao struct {
	Data  string `json:"data"`
	Fuso  string `json:"fuso"`
	Conta string `json:"conta"`
}

// exibicaoDe devolve a data exibida e o fuso do login. ok é false sem arquivo,
// com arquivo corrompido, sem registro do login, ou quando o registro não
// bate mais com a data da conta no chage (a validade mudou por fora).
func exibicaoDe(username string, conta time.Time) (data, fuso string, ok bool) {
	if conta.IsZero() {
		return "", "", false
	}
	raw, err := os.ReadFile(ArquivoExibicao)
	if err != nil {
		return "", "", false
	}
	var registros map[string]registroExibicao
	if err := json.Unmarshal(raw, &registros); err != nil {
		return "", "", false
	}
	r, existe := registros[username]
	if !existe || r.Conta != conta.Format("2006-01-02") {
		return "", "", false
	}
	return r.Data, r.Fuso, true
}
