package user_use_case

import (
	"time"
	// Base de fusos embutida: sem zoneinfo na VPS um fuso como Manaus cairia
	// em UTC-3 fixo e o corte das 23:59 sairia 1 h errado.
	_ "time/tzdata"

	"github.com/DemonHunter29/CheckUser/src/domain/entity"
)

// Validade devolve a data (dd/mm/aaaa) e os dias que o app mostra.
// Com a data exibida do SSHorizon, o cliente vê D: o último dia mostra 1 e
// depois das 23:59 de D mostra 0. Sem ela, vale a conta de sempre.
func Validade(u *entity.User, now time.Time) (string, int) {
	antiga := func() (string, int) {
		return u.ExpiresAt.Format("02/01/2006"), int(u.ExpiresAt.Sub(now).Hours() / 24)
	}
	if u.ExibeData == "" {
		return antiga()
	}
	loc := carregarFuso(u.ExibeFuso)
	d, err := time.ParseInLocation("2006-01-02", u.ExibeData, loc)
	if err != nil {
		return antiga()
	}
	data := d.Format("02/01/2006")
	corte := time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 0, 0, loc)
	if !now.Before(corte) {
		return data, 0
	}
	// Por data civil, para o horário de verão não errar a conta.
	h := now.In(loc)
	hoje := time.Date(h.Year(), h.Month(), h.Day(), 0, 0, 0, 0, time.UTC)
	dia := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	return data, int(dia.Sub(hoje).Hours()/24) + 1
}

// validadeInexistente é a resposta para login que não existe: vencido ontem.
func validadeInexistente(now time.Time) (string, int) {
	return now.In(carregarFuso("")).AddDate(0, 0, -1).Format("02/01/2006"), 0
}

func carregarFuso(nome string) *time.Location {
	if nome != "" && nome != "Local" {
		if loc, err := time.LoadLocation(nome); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return loc
	}
	return time.FixedZone("UTC-3", -3*3600)
}
