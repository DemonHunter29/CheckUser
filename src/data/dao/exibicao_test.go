package dao

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExibicaoDe(t *testing.T) {
	dir := t.TempDir()
	ArquivoExibicao = filepath.Join(dir, "exibicao.json")
	json := `{"ana":{"data":"2026-10-31","fuso":"America/Sao_Paulo","conta":"2026-11-02"}}`
	if err := os.WriteFile(ArquivoExibicao, []byte(json), 0o600); err != nil {
		t.Fatal(err)
	}

	conta := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	data, fuso, ok := exibicaoDe("ana", conta)
	if !ok || data != "2026-10-31" || fuso != "America/Sao_Paulo" {
		t.Fatalf("got (%q, %q, %v)", data, fuso, ok)
	}
	if _, _, ok := exibicaoDe("ana", time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)); ok {
		t.Error("conta diferente deveria dar !ok")
	}
	if _, _, ok := exibicaoDe("ana", time.Time{}); ok {
		t.Error("conta zero deveria dar !ok")
	}
	if _, _, ok := exibicaoDe("bia", conta); ok {
		t.Error("login ausente deveria dar !ok")
	}

	if err := os.WriteFile(ArquivoExibicao, []byte("{nao json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := exibicaoDe("ana", conta); ok {
		t.Error("arquivo corrompido deveria dar !ok")
	}

	ArquivoExibicao = filepath.Join(dir, "nao-existe.json")
	if _, _, ok := exibicaoDe("ana", conta); ok {
		t.Error("arquivo ausente deveria dar !ok")
	}
}
