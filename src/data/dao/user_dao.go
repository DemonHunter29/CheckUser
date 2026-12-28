package dao

import (
	"context"
	"errors"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DemonHunter29/CheckUser/src/data/conta"
	"github.com/DemonHunter29/CheckUser/src/domain/contract"
	"github.com/DemonHunter29/CheckUser/src/domain/entity"
)

// ArquivoUsuarios guarda o limite de conexões, uma linha "login limite" por
// login. É uma var para os testes poderem trocar o caminho.
var ArquivoUsuarios = "/root/usuarios.db"

type userDAO struct {
	executor contract.Executor
}

func NewUserDAO(executor contract.Executor) contract.UserDAO {
	return &userDAO{
		executor: executor,
	}
}

func (u *userDAO) FindByUsername(ctx context.Context, username string) (*entity.User, error) {
	c, err := conta.Buscar(username)
	if err != nil {
		// Só é inexistente quem não está no passwd nem nos clientes do
		// Xray/V2Ray. Na dúvida, vale a resposta de sempre.
		if errors.Is(err, conta.ErrNaoExiste) && !clienteDoProxy(username) {
			return inexistente(username), nil
		}
		log.Printf("[validade] sem conta no Linux para %q: %v", username, err)
		limite, _ := limiteDoArquivo(username)
		return &entity.User{ID: -1, Username: username, ExpiresAt: semValidade(), Limit: limite}, nil
	}
	if !c.Cliente() {
		return inexistente(username), nil
	}

	user := &entity.User{ID: c.UID, Username: username}
	user.ExpiresAt, err = u.getExpirationDate(ctx, username)
	if err != nil {
		log.Printf("[validade] chage de %q: %v", username, err)
		user.ExpiresAt = semValidade()
	} else if d, f, ok := exibicaoDe(username, user.ExpiresAt); ok {
		user.ExibeData, user.ExibeFuso = d, f
	}
	user.Limit, user.LinhaPropria = u.getConnectionLimit(ctx, username)
	return user, nil
}

func inexistente(username string) *entity.User {
	return &entity.User{ID: -1, Username: username, Limit: limitePadrao, Inexistente: true}
}

// semValidade é a data de quando não dá para saber a validade.
func semValidade() time.Time { return time.Now().Add(time.Hour * 24 * 31) }

const limitePadrao = 1

var (
	limiteVPS = regexp.MustCompile(`connection_limit:\s*(\d+)`)
	limitePHP = regexp.MustCompile(`\|\s*(\d+)`)
	digitos   = regexp.MustCompile(`^\d+`)
)

// getConnectionLimit devolve o limite do login e se ele tem linha própria no
// ArquivoUsuarios, que tem a última palavra. O login já tem de ter sido achado
// no passwd: ele vai como argumento de comando.
func (u *userDAO) getConnectionLimit(ctx context.Context, username string) (int, bool) {
	if limite, ok := limiteDoArquivo(username); ok {
		return limite, true
	}
	limite := limitePadrao
	vpsOut, _ := u.executor.Execute(ctx, "vps", "view", "-u", username)
	if m := limiteVPS.FindStringSubmatch(vpsOut); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			limite = n
		}
	}
	phpOut, _ := u.executor.Execute(ctx, "php", "/opt/DragonCore/menu.php", "printlim2", username)
	if m := limitePHP.FindStringSubmatch(phpOut); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			limite = n
		}
	}
	return limite, false
}

// limiteDoArquivo lê o limite da linha do login no ArquivoUsuarios, por
// comparação exata com o primeiro campo.
func limiteDoArquivo(username string) (int, bool) {
	dados, err := os.ReadFile(ArquivoUsuarios)
	if err != nil {
		return limitePadrao, false
	}
	for _, linha := range strings.Split(string(dados), "\n") {
		campos := strings.Fields(linha)
		if len(campos) < 2 || campos[0] != username {
			continue
		}
		if n, err := strconv.Atoi(digitos.FindString(campos[1])); err == nil {
			return n, true
		}
	}
	return limitePadrao, false
}

func (u *userDAO) getExpirationDate(ctx context.Context, username string) (time.Time, error) {
	output, err := u.executor.Execute(ctx, "chage", "-l", "--", username)
	if err != nil {
		return time.Time{}, err
	}

	search := regexp.MustCompile(`Account expires\s*:\s*(.*)`).FindStringSubmatch(output)
	if len(search) < 2 {
		return time.Time{}, nil
	}

	expirationDate, err := time.Parse("Jan 02, 2006", search[1])
	if err != nil {
		return time.Time{}, err
	}

	return expirationDate, nil
}
