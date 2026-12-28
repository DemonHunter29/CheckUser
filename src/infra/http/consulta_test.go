package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DemonHunter29/CheckUser/src/data/conta"
	"github.com/DemonHunter29/CheckUser/src/data/dao"
	"github.com/DemonHunter29/CheckUser/src/data/repository"
	"github.com/DemonHunter29/CheckUser/src/domain/contract"
	"github.com/DemonHunter29/CheckUser/src/domain/entity"
	"github.com/DemonHunter29/CheckUser/src/infra/factory"
)

const (
	uuidAna     = "11111111-1111-4111-8111-111111111111"
	uuidSemLin  = "22222222-2222-4222-8222-222222222222"
	uuidBia     = "33333333-3333-4333-8333-333333333333"
	uuidNinguem = "99999999-9999-4999-8999-999999999999"
)

// execFalso responde no lugar do chage e do ps e anota o que foi pedido.
type execFalso struct {
	mu       sync.Mutex
	validade map[string]string // login → texto do chage; ausente = erro
	sshd     map[string]int    // login ou UID → processos sshd
	chamadas [][]string
}

func (e *execFalso) Execute(_ context.Context, programa string, args ...string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.chamadas = append(e.chamadas, append([]string{programa}, args...))
	alvo := ""
	if len(args) > 0 {
		alvo = args[len(args)-1]
	}
	switch programa {
	case "chage":
		if v, ok := e.validade[alvo]; ok {
			return "Last password change : Jan 01, 2026\nAccount expires\t\t\t\t\t\t: " + v, nil
		}
		return "", errors.New("exit status 1")
	case "ps":
		return "    PID TTY          TIME CMD\n" + strings.Repeat("   4242 ?        00:00:00 sshd\n", e.sshd[alvo]), nil
	case "pkill":
		return "", nil
	}
	return "", errors.New("programa não instalado")
}

func (e *execFalso) de(programa string) [][]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out [][]string
	for _, c := range e.chamadas {
		if c[0] == programa {
			out = append(out, c)
		}
	}
	return out
}

func (e *execFalso) total() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.chamadas)
}

type cenario struct {
	t    *testing.T
	exec *execFalso
	dir  string
	url  string
}

const passwdPadrao = `root:x:0:0:root:/root:/bin/bash
www-data:x:33:33:www-data:/var/www:/usr/sbin/nologin
nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin
joana:x:1001:1001::/home/joana:/bin/false
bia:x:1002:1002::/home/bia:/bin/false
semlinha:x:1003:1003::/home/semlinha:/bin/false
`

const usuariosPadrao = "joana 5\nbia 2\n"

func novoCenario(t *testing.T) *cenario {
	t.Helper()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	c := &cenario{t: t, dir: t.TempDir(), exec: &execFalso{
		validade: map[string]string{
			"root": "never", "www-data": "never", "nobody": "never",
			"joana": daqui(10), "bia": daqui(20), "semlinha": daqui(15),
		},
		sshd: map[string]int{},
	}}
	trocar(t, &conta.ArquivoPasswd, c.grava("passwd", passwdPadrao))
	trocar(t, &dao.ArquivoUsuarios, c.grava("usuarios.db", usuariosPadrao))
	trocar(t, &dao.ArquivoExibicao, filepath.Join(c.dir, "exibicao.json"))
	trocar(t, &dao.ConfigsXray, []string{filepath.Join(c.dir, "xray.json")})
	trocar(t, &dao.ConfigsV2Ray, []string{filepath.Join(c.dir, "v2ray.json")})
	// Sem esperar o disco a cada gravação: aqui só importa o conteúdo.
	trocar(t, &repository.ArquivoDB, "file:"+filepath.Join(c.dir, "db.sqlite3")+"?_pragma=synchronous(off)&_pragma=journal_mode(memory)")
	trocar(t, &factory.NovoExecutor, func() contract.Executor { return c.exec })
	return c
}

func trocar[T any](t *testing.T, alvo *T, valor T) {
	antigo := *alvo
	*alvo = valor
	t.Cleanup(func() { *alvo = antigo })
}

func daqui(dias int) string { return time.Now().AddDate(0, 0, dias).Format("Jan 02, 2006") }

func (c *cenario) grava(nome, conteudo string) string {
	c.t.Helper()
	p := filepath.Join(c.dir, nome)
	if err := os.WriteFile(p, []byte(conteudo), 0o600); err != nil {
		c.t.Fatal(err)
	}
	return p
}

func (c *cenario) xray(nome string, clientes ...string) {
	c.grava(nome, `{"inbounds":[{"tag":"api","port":1},{"settings":{"clients":[`+strings.Join(clientes, ",")+`]}}]}`)
}

func cliente(id, email string) string { return fmt.Sprintf(`{"id":%q,"email":%q}`, id, email) }

func (c *cenario) aparelho(id, login string) {
	c.t.Helper()
	if err := repository.NewSQLiteDeviceRepository().Save(context.Background(), &entity.Device{ID: id, Username: login}); err != nil {
		c.t.Fatal(err)
	}
}

// aparelhos devolve "login/id" de tudo o que está gravado.
func (c *cenario) aparelhos() []string {
	c.t.Helper()
	ds, err := repository.NewSQLiteDeviceRepository().ListAll(context.Background())
	if err != nil {
		c.t.Fatal(err)
	}
	out := []string{}
	for _, d := range ds {
		out = append(out, d.Username+"/"+d.ID)
	}
	return out
}

func (c *cenario) get(caminho string) (int, string) {
	c.t.Helper()
	if c.url == "" {
		srv := httptest.NewServer(novoServidor())
		c.t.Cleanup(srv.Close)
		c.url = srv.URL
	}
	resp, err := http.Get(c.url + caminho)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	corpo, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(corpo)
}

type resposta struct {
	id       int
	login    string
	data     string
	dias     int
	limite   int
	conexoes int
}

func (c *cenario) ler(caminho, campoData, campoDias, campoLimite, campoConexoes string) resposta {
	c.t.Helper()
	status, corpo := c.get(caminho)
	if status != 200 {
		c.t.Fatalf("GET %s: status %d: %s", caminho, status, corpo)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(corpo), &m); err != nil {
		c.t.Fatal(err)
	}
	campos := []string{"id", "username", campoData, campoDias, campoLimite, campoConexoes}
	if len(m) != len(campos) {
		c.t.Fatalf("GET %s: campos mudaram: %s", caminho, corpo)
	}
	for _, k := range campos {
		if _, ok := m[k]; !ok {
			c.t.Fatalf("GET %s: falta o campo %s: %s", caminho, k, corpo)
		}
	}
	n := func(k string) int { return int(m[k].(float64)) }
	return resposta{n("id"), m["username"].(string), m[campoData].(string), n(campoDias), n(campoLimite), n(campoConexoes)}
}

func (c *cenario) details(login string) resposta {
	c.t.Helper()
	return c.ler("/details/"+url.PathEscape(login), "expires_at", "expires_days", "limit", "connections")
}

func (c *cenario) check(login, aparelho string) resposta {
	c.t.Helper()
	return c.ler("/check/"+url.PathEscape(login)+"?deviceId="+aparelho,
		"expiration_date", "expiration_days", "limit_connections", "count_connections")
}

func (c *cenario) quer(got, want resposta) {
	c.t.Helper()
	if got != want {
		c.t.Errorf("resposta:\n got %+v\nwant %+v", got, want)
	}
}

func dataBR(dias int) string { return time.Now().AddDate(0, 0, dias).Format("02/01/2006") }

func inexistente(login string) resposta {
	sp, _ := time.LoadLocation("America/Sao_Paulo")
	return resposta{-1, login, time.Now().In(sp).AddDate(0, 0, -1).Format("02/01/2006"), 0, 1, 0}
}

// semValidade é a resposta de quando não dá para saber a validade.
func semValidade(id int, login string, limite, conexoes int) resposta {
	return resposta{id, login, time.Now().Add(31 * 24 * time.Hour).Format("02/01/2006"), 30, limite, conexoes}
}

func diasAte(dias int) int {
	d, _ := time.Parse("Jan 02, 2006", daqui(dias))
	return int(time.Until(d).Hours() / 24)
}

// ── Login que não existe ────────────────────────────────────────────────────

func TestLoginInexistente(t *testing.T) {
	for _, login := range []string{"inventado", "ana", "joan", "oana", "jo.*", "JOANA", "tem espaco", "-l", "--help", "joana:x", "(", "1001", uuidNinguem} {
		t.Run(login, func(t *testing.T) {
			c := novoCenario(t)
			c.exec.sshd[login] = 9
			c.xray("xray.json", cliente(uuidBia, "bia"))
			c.quer(c.details(login), inexistente(login))
			c.quer(c.check(login, "cel1"), inexistente(login))
			if a := c.aparelhos(); len(a) != 0 {
				t.Errorf("gravou aparelho: %v", a)
			}
			if n := c.exec.total(); n != 0 {
				t.Errorf("rodou comando: %v", c.exec.chamadas)
			}
		})
	}
}

func TestLoginInexistenteComAparelhoJaGravado(t *testing.T) {
	c := novoCenario(t)
	c.exec.sshd["ana"] = 9
	c.aparelho("cel1", "ana")
	c.quer(c.check("ana", "cel1"), inexistente("ana"))
	if n := c.exec.total(); n != 0 {
		t.Errorf("rodou comando: %v", c.exec.chamadas)
	}
}

// ── Conta do sistema ────────────────────────────────────────────────────────

func TestContaDoSistemaRespondeComoInexistente(t *testing.T) {
	for _, login := range []string{"root", "www-data", "nobody"} {
		t.Run(login, func(t *testing.T) {
			c := novoCenario(t)
			c.grava("usuarios.db", usuariosPadrao+login+" 1\n")
			c.exec.sshd[login] = 9
			c.xray("xray.json", cliente(uuidAna, login))
			c.aparelho("cel1", login)
			c.quer(c.details(login), inexistente(login))
			c.quer(c.check(login, "cel1"), inexistente(login))
			c.quer(c.check(login, "cel2"), inexistente(login))
			c.quer(c.check(uuidAna, "cel3"), inexistente(login))
			if a := c.aparelhos(); !reflect.DeepEqual(a, []string{login + "/cel1"}) {
				t.Errorf("aparelhos mudaram: %v", a)
			}
			if n := c.exec.total(); n != 0 {
				t.Errorf("rodou comando: %v", c.exec.chamadas)
			}
		})
	}
}

// ── Limite ──────────────────────────────────────────────────────────────────

func TestLimiteDeCadaLogin(t *testing.T) {
	for _, db := range []string{"joana 5\nana 2\n", "ana 2\njoana 5\n", "joana\t5\r\nana  2", "ana.x 9\njoana 5\nana 2\n"} {
		c := novoCenario(t)
		c.grava("passwd", passwdPadrao+"ana:x:1010:1010::/home/ana:/bin/false\n")
		c.exec.validade["ana"] = daqui(7)
		c.grava("usuarios.db", db)
		if l := c.details("ana").limite; l != 2 {
			t.Errorf("%q: ana com limite %d", db, l)
		}
		if l := c.details("joana").limite; l != 5 {
			t.Errorf("%q: joana com limite %d", db, l)
		}
	}
}

func TestLoginSemLinhaNaoHerdaLimite(t *testing.T) {
	c := novoCenario(t)
	c.grava("passwd", passwdPadrao+"ana:x:1010:1010::/home/ana:/bin/false\n")
	c.exec.validade["ana"] = daqui(7)
	if l := c.details("ana").limite; l != 1 {
		t.Errorf("limite %d", l)
	}
}

// ── Respostas que não podem mudar ───────────────────────────────────────────

func TestClienteNormal(t *testing.T) {
	c := novoCenario(t)
	c.exec.sshd["bia"], c.exec.sshd["1002"] = 1, 1
	want := resposta{1002, "bia", dataBR(20), diasAte(20), 2, 1}
	c.quer(c.details("bia"), want)
	c.quer(c.check("bia", "cel1"), want)
	c.quer(c.check("bia", "cel1"), want)
	if a := c.aparelhos(); !reflect.DeepEqual(a, []string{"bia/cel1"}) {
		t.Errorf("aparelhos: %v", a)
	}
}

func TestClienteComDataExibida(t *testing.T) {
	c := novoCenario(t)
	sp, _ := time.LoadLocation("America/Sao_Paulo")
	hoje := time.Now().In(sp)
	conta := time.Now().AddDate(0, 0, 20).Format("2006-01-02")
	c.grava("exibicao.json", fmt.Sprintf(`{"bia":{"data":%q,"fuso":"America/Sao_Paulo","conta":%q}}`,
		hoje.AddDate(0, 0, 18).Format("2006-01-02"), conta))
	want := resposta{1002, "bia", hoje.AddDate(0, 0, 18).Format("02/01/2006"), 19, 2, 0}
	c.quer(c.details("bia"), want)
	c.quer(c.check("bia", "cel1"), want)
}

func TestSemSaberAValidadeMantemAResposta(t *testing.T) {
	t.Run("passwd ausente", func(t *testing.T) {
		c := novoCenario(t)
		os.Remove(conta.ArquivoPasswd)
		// Sem o passwd o chage também não funciona.
		c.exec.validade = nil
		c.quer(c.details("bia"), semValidade(-1, "bia", 2, 0))
		c.quer(c.check("bia", "cel1"), semValidade(-1, "bia", 2, 0))
		if a := c.aparelhos(); !reflect.DeepEqual(a, []string{"bia/cel1"}) {
			t.Errorf("aparelhos: %v", a)
		}
	})
	t.Run("passwd vazio", func(t *testing.T) {
		c := novoCenario(t)
		c.grava("passwd", "")
		c.exec.validade = nil
		c.quer(c.details("bia"), semValidade(-1, "bia", 2, 0))
	})
	t.Run("linha do passwd sem UID", func(t *testing.T) {
		c := novoCenario(t)
		c.grava("passwd", "root:x:0:0::/root:/bin/bash\nbia:x\n")
		c.exec.validade = nil
		c.quer(c.details("bia"), semValidade(-1, "bia", 2, 0))
	})
	t.Run("chage falhando", func(t *testing.T) {
		c := novoCenario(t)
		c.exec.validade = nil
		c.quer(c.details("bia"), semValidade(1002, "bia", 2, 0))
		c.quer(c.check("bia", "cel1"), semValidade(1002, "bia", 2, 0))
	})
	t.Run("never", func(t *testing.T) {
		c := novoCenario(t)
		c.exec.validade["bia"] = "never"
		c.quer(c.details("bia"), semValidade(1002, "bia", 2, 0))
		c.quer(c.check("bia", "cel1"), semValidade(1002, "bia", 2, 0))
	})
}

func TestFalhaVaiParaOLog(t *testing.T) {
	casos := map[string]func(c *cenario){
		"passwd": func(c *cenario) { os.Remove(conta.ArquivoPasswd) },
		"chage":  func(c *cenario) { c.exec.validade = nil },
		"never":  func(c *cenario) { c.exec.validade["bia"] = "never" },
	}
	for nome, estragar := range casos {
		t.Run(nome, func(t *testing.T) {
			c := novoCenario(t)
			estragar(c)
			var sb strings.Builder
			log.SetOutput(&sb)
			c.details("bia")
			log.SetOutput(io.Discard)
			if !strings.Contains(sb.String(), "[validade]") {
				t.Errorf("sem registro no log:\n%s", sb.String())
			}
		})
	}
}

// ── Xray e V2Ray ────────────────────────────────────────────────────────────

func TestUUIDMostraAValidadeDoLogin(t *testing.T) {
	for _, arq := range []string{"xray.json", "v2ray.json"} {
		t.Run(arq, func(t *testing.T) {
			c := novoCenario(t)
			c.xray(arq, cliente(uuidBia, "bia"))
			want := resposta{1002, "bia", dataBR(20), diasAte(20), 2, 0}
			c.quer(c.details(uuidBia), want)
			c.quer(c.details(strings.ToUpper(uuidBia)), want)
			c.quer(c.check(uuidBia, "cel1"), want)
		})
	}
}

func TestClienteXraySemContaNoLinux(t *testing.T) {
	for _, arq := range []string{"xray.json", "v2ray.json"} {
		for _, chamada := range []string{uuidSemLin, "sologin"} {
			t.Run(arq+" "+chamada, func(t *testing.T) {
				c := novoCenario(t)
				c.xray(arq, cliente(uuidSemLin, "sologin"))
				c.quer(c.details(chamada), semValidade(-1, "sologin", 1, 0))
				c.quer(c.check(chamada, "cel1"), semValidade(-1, "sologin", 1, 0))
				if a := c.aparelhos(); !reflect.DeepEqual(a, []string{"sologin/cel1"}) {
					t.Errorf("aparelhos: %v", a)
				}
				if n := c.exec.total(); n != 0 {
					t.Errorf("rodou comando: %v", c.exec.chamadas)
				}
			})
		}
	}
}

func TestConfigDoXrayIlegivelNaoDaVencido(t *testing.T) {
	for _, arq := range []string{"xray.json", "v2ray.json"} {
		c := novoCenario(t)
		c.grava(arq, "{nao e json")
		c.quer(c.details("sologin"), semValidade(-1, "sologin", 1, 0))
		c.quer(c.details(uuidSemLin), semValidade(-1, uuidSemLin, 1, 0))
	}
}

// ── Acima do limite ─────────────────────────────────────────────────────────

func TestAcimaDoLimite(t *testing.T) {
	bia := resposta{1002, "bia", dataBR(20), diasAte(20), 2, 3}
	casos := []struct {
		nome    string
		login   string
		uid     string
		dono    string // de quem é o aparelho gravado; vazio = nenhum
		want    resposta
		encerra [][]string
	}{
		{"aparelho do próprio login", "bia", "1002", "bia", bia, [][]string{{"pkill", "-u", "1002", "sshd"}}},
		{"aparelho de outro login", "bia", "1002", "joana", bia, nil},
		{"aparelho desconhecido", "bia", "1002", "", bia, nil},
		{"login sem linha própria", "semlinha", "1003", "semlinha",
			resposta{1003, "semlinha", dataBR(15), diasAte(15), 1, 2}, nil},
	}
	for _, k := range casos {
		t.Run(k.nome, func(t *testing.T) {
			c := novoCenario(t)
			c.exec.sshd[k.login], c.exec.sshd[k.uid] = 7, 7
			antes := []string{}
			if k.dono != "" {
				c.aparelho("cel1", k.dono)
				antes = append(antes, k.dono+"/cel1")
			}
			c.quer(c.check(k.login, "cel1"), k.want)
			if got := c.exec.de("pkill"); !reflect.DeepEqual(got, k.encerra) {
				t.Errorf("pkill: got %v, want %v", got, k.encerra)
			}
			if a := c.aparelhos(); !reflect.DeepEqual(a, antes) {
				t.Errorf("aparelhos: %v, want %v", a, antes)
			}
		})
	}
}

func TestTrocarDeLoginNoMesmoAparelhoNaoBloqueia(t *testing.T) {
	c := novoCenario(t)
	c.aparelho("cel1", "joana")
	c.exec.sshd["bia"], c.exec.sshd["1002"] = 2, 2
	c.quer(c.check("bia", "cel1"), resposta{1002, "bia", dataBR(20), diasAte(20), 2, 2})
}

func TestComandosRecebemOUID(t *testing.T) {
	c := novoCenario(t)
	c.details("bia")
	if got := c.exec.de("ps"); !reflect.DeepEqual(got, [][]string{{"ps", "-u", "1002"}}) {
		t.Errorf("ps: %v", got)
	}
}

func TestNomeForaDoComumContinuaAceito(t *testing.T) {
	for _, login := range []string{"-ana", "Ana.Maria", "ana$", "5511999", "ana maria"} {
		t.Run(login, func(t *testing.T) {
			c := novoCenario(t)
			c.grava("passwd", passwdPadrao+login+":x:1010:1010::/home/x:/bin/false\n")
			c.exec.validade[login] = daqui(7)
			c.quer(c.details(login), resposta{1010, login, dataBR(7), diasAte(7), 1, 0})
			if got := c.exec.de("chage"); !reflect.DeepEqual(got, [][]string{{"chage", "-l", "--", login}}) {
				t.Errorf("chage: %q", got)
			}
		})
	}
}

// ── Rotas ───────────────────────────────────────────────────────────────────

func TestRotas(t *testing.T) {
	c := novoCenario(t)
	for caminho, want := range map[string]int{
		"/": 200, "/count": 200, "/details/bia": 200, "/check/bia?deviceId=cel1": 200,
		"/device": 404, "/devices/list": 404, "/devices/list/bia": 404, "/devices/count": 404,
	} {
		if got, _ := c.get(caminho); got != want {
			t.Errorf("GET %s: %d, want %d", caminho, got, want)
		}
	}
	if _, corpo := c.get("/"); strings.Contains(corpo, "/device") {
		t.Error("a página inicial ainda aponta para /device")
	}
}
