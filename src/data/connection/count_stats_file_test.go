package connection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const layoutStats = "2006-01-02 15:04:05"

// statsComEntrada grava um stats.json com uma entrada da usuária "ana" e
// devolve um contador apontando pra ele, com o relógio fixado em agora.
func statsComEntrada(t *testing.T, entrada map[string]any, agora time.Time) *statsFileConnection {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stats.json")
	data, err := json.Marshal(map[string]any{"10.0.0.2": entrada})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return &statsFileConnection{path: path, now: func() time.Time { return agora }}
}

func contar(t *testing.T, s *statsFileConnection) int {
	t.Helper()
	n, err := s.ByUsername(context.Background(), "ana")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEntradaComStaleAfterVelhaNaoConta(t *testing.T) {
	agora := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	s := statsComEntrada(t, map[string]any{
		"id":            "ana",
		"last_seen_at":  agora.Add(-71 * time.Second).Format(layoutStats),
		"stale_after_s": 70,
	}, agora)
	if n := contar(t, s); n != 0 {
		t.Fatalf("entrada velha contou %d, esperado 0", n)
	}
}

func TestEntradaComStaleAfterRecenteConta(t *testing.T) {
	agora := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	s := statsComEntrada(t, map[string]any{
		"id":            "ana",
		"last_seen_at":  agora.Add(-69 * time.Second).Format(layoutStats),
		"stale_after_s": 70,
	}, agora)
	if n := contar(t, s); n != 1 {
		t.Fatalf("entrada recente contou %d, esperado 1", n)
	}
}

func TestEntradaSemCampoContaSempre(t *testing.T) {
	agora := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	s := statsComEntrada(t, map[string]any{
		"id":           "ana",
		"last_seen_at": agora.Add(-72 * time.Hour).Format(layoutStats),
	}, agora)
	if n := contar(t, s); n != 1 {
		t.Fatalf("entrada sem stale_after_s contou %d, esperado 1", n)
	}
}

// Quem grava usa a hora local da VPS sem fuso; lida como UTC, uma VPS em
// UTC-3 daria 3 h de idade e a entrada deixaria de contar.
func TestStaleAfterNaHoraLocal(t *testing.T) {
	antigo := time.Local
	time.Local = time.FixedZone("BRT", -3*3600)
	t.Cleanup(func() { time.Local = antigo })

	agora := time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)
	s := statsComEntrada(t, map[string]any{
		"id":            "ana",
		"last_seen_at":  agora.In(time.Local).Add(-10 * time.Second).Format(layoutStats),
		"stale_after_s": 70,
	}, agora)
	if n := contar(t, s); n != 1 {
		t.Fatalf("entrada de 10 s na hora local contou %d, esperado 1", n)
	}
}
