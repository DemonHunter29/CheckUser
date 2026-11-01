package user_use_case

import (
	"testing"
	"time"

	"github.com/DemonHunter29/CheckUser/src/domain/entity"
)

func em(t *testing.T, loc string, y int, m time.Month, d, h, mi, s int) time.Time {
	t.Helper()
	l, err := time.LoadLocation(loc)
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(y, m, d, h, mi, s, 0, l)
}

func TestValidadeExibida(t *testing.T) {
	const sp = "America/Sao_Paulo"
	casos := []struct {
		nome string
		fuso string
		now  time.Time
		dias int
	}{
		{"SP 01/10 meio-dia", sp, em(t, sp, 2026, 10, 1, 12, 0, 0), 31},
		{"SP 30/10 meio-dia", sp, em(t, sp, 2026, 10, 30, 12, 0, 0), 2},
		{"SP 31/10 00:00", sp, em(t, sp, 2026, 10, 31, 0, 0, 0), 1},
		{"SP 31/10 23:58:59", sp, em(t, sp, 2026, 10, 31, 23, 58, 59), 1},
		{"SP 31/10 23:59:00", sp, em(t, sp, 2026, 10, 31, 23, 59, 0), 0},
		{"SP 01/11 08:00", sp, em(t, sp, 2026, 11, 1, 8, 0, 0), 0},
		{"Manaus 23:30", "America/Manaus", em(t, sp, 2026, 11, 1, 0, 30, 0), 1},
		{"Manaus 23:59", "America/Manaus", em(t, sp, 2026, 11, 1, 0, 59, 0), 0},
		{"fuso invalido", "Nada/Invalido", em(t, sp, 2026, 10, 31, 23, 59, 0), 0},
		{"fuso vazio", "", em(t, sp, 2026, 10, 31, 23, 30, 0), 1},
		{"fuso Local", "Local", em(t, sp, 2026, 10, 31, 23, 30, 0), 1},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			u := &entity.User{
				ExpiresAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
				ExibeData: "2026-10-31",
				ExibeFuso: c.fuso,
			}
			data, dias := Validade(u, c.now)
			if data != "31/10/2026" || dias != c.dias {
				t.Errorf("got (%q, %d), want (31/10/2026, %d)", data, dias, c.dias)
			}
		})
	}
}

func TestValidadeSemExibicaoIgualAntes(t *testing.T) {
	u := &entity.User{ExpiresAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)}
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	data, dias := Validade(u, now)
	if data != "02/11/2026" || dias != 2 {
		t.Errorf("got (%q, %d)", data, dias)
	}
}

func TestValidadeExibeDataInvalidaCaiNaAntiga(t *testing.T) {
	u := &entity.User{ExpiresAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), ExibeData: "lixo"}
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	data, dias := Validade(u, now)
	if data != "02/11/2026" || dias != 2 {
		t.Errorf("got (%q, %d)", data, dias)
	}
}
