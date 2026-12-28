// Package conta consulta as contas do Linux.
package conta

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ArquivoPasswd é uma var para os testes poderem trocar o caminho.
var ArquivoPasswd = "/etc/passwd"

// ErrNaoExiste diz que o passwd foi lido e o login não está nele. Qualquer
// outro erro de Buscar significa que não deu para saber.
var ErrNaoExiste = errors.New("login não existe")

const (
	menorUIDCliente = 1000
	uidNobody       = 65534
)

type Conta struct {
	Login string
	UID   int
}

// Cliente diz se a conta é de cliente, e não do sistema.
func (c Conta) Cliente() bool {
	return c.UID >= menorUIDCliente && c.UID != uidNobody
}

// UIDTexto é o UID como argumento de comando.
func (c Conta) UIDTexto() string { return strconv.Itoa(c.UID) }

// Buscar procura o login pelo primeiro campo do passwd, por comparação exata.
func Buscar(login string) (Conta, error) {
	dados, err := os.ReadFile(ArquivoPasswd)
	if err != nil {
		return Conta{}, err
	}
	linhas := 0
	for _, linha := range strings.Split(string(dados), "\n") {
		campos := strings.Split(linha, ":")
		if len(campos) < 2 {
			continue
		}
		linhas++
		if campos[0] != login || login == "" {
			continue
		}
		if len(campos) < 3 {
			return Conta{}, fmt.Errorf("linha incompleta em %s", ArquivoPasswd)
		}
		uid, err := strconv.Atoi(campos[2])
		if err != nil {
			return Conta{}, fmt.Errorf("UID inválido em %s: %w", ArquivoPasswd, err)
		}
		return Conta{Login: login, UID: uid}, nil
	}
	if linhas == 0 {
		return Conta{}, fmt.Errorf("%s sem nenhuma conta", ArquivoPasswd)
	}
	return Conta{}, ErrNaoExiste
}

// BuscarCliente é Buscar para quem vai rodar um comando: só devolve ok para
// conta de cliente encontrada no passwd.
func BuscarCliente(login string) (Conta, bool) {
	c, err := Buscar(login)
	return c, err == nil && c.Cliente()
}
