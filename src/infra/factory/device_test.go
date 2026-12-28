package factory

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DemonHunter29/CheckUser/src/data/repository"
	"github.com/DemonHunter29/CheckUser/src/domain/entity"
)

func saida(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	antiga := os.Stdout
	os.Stdout = w
	log.SetOutput(w)
	f()
	os.Stdout = antiga
	log.SetOutput(os.Stderr)
	w.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

// Os comandos --list-all-devices, --list-devices, --delete-devices e
// --delete-db são os que o menu usa.
func TestComandosDeAparelhos(t *testing.T) {
	antigo := repository.ArquivoDB
	t.Cleanup(func() { repository.ArquivoDB = antigo })
	// Sem esperar o disco a cada gravação: aqui só importa o conteúdo.
	repository.ArquivoDB = "file:" + filepath.Join(t.TempDir(), "db.sqlite3") + "?_pragma=synchronous(off)&_pragma=journal_mode(memory)"
	ctx := context.Background()
	repo := repository.NewSQLiteDeviceRepository()
	for id, login := range map[string]string{"cel1": "ana", "cel2": "ana", "cel3": "joana"} {
		if err := repo.Save(ctx, &entity.Device{ID: id, Username: login}); err != nil {
			t.Fatal(err)
		}
	}
	todos := func() string { return saida(t, func() { MakeListDevicesPresenter().Present(ctx) }) }
	doLogin := func(l string) string {
		return saida(t, func() { MakeListDevicesByUsernamePresenter().Present(ctx, l) })
	}

	if s := todos(); !strings.Contains(s, "ana - cel1") || !strings.Contains(s, "ana - cel2") || !strings.Contains(s, "joana - cel3") {
		t.Errorf("listar todos: %q", s)
	}
	if s := doLogin("ana"); !strings.Contains(s, "cel1") || !strings.Contains(s, "cel2") || strings.Contains(s, "cel3") {
		t.Errorf("listar ana: %q", s)
	}
	saida(t, func() { MakeDeleteDeviceByUsernamePresenter().Present(ctx, "ana") })
	if s := todos(); strings.Contains(s, "cel1") || strings.Contains(s, "cel2") || !strings.Contains(s, "joana - cel3") {
		t.Errorf("depois de apagar ana: %q", s)
	}
	saida(t, repository.DeleteDB)
	if s := todos(); !strings.Contains(s, "No devices found") {
		t.Errorf("depois de limpar o banco: %q", s)
	}
}
