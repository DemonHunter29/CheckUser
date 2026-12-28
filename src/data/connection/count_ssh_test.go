package connection

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/DemonHunter29/CheckUser/src/data/conta"
)

type execAnota struct{ chamadas [][]string }

func (e *execAnota) Execute(_ context.Context, programa string, args ...string) (string, error) {
	e.chamadas = append(e.chamadas, append([]string{programa}, args...))
	return "", nil
}

func TestKillSoAceitaCliente(t *testing.T) {
	antigo := conta.ArquivoPasswd
	t.Cleanup(func() { conta.ArquivoPasswd = antigo })
	conta.ArquivoPasswd = filepath.Join(t.TempDir(), "passwd")
	passwd := "root:x:0:0::/root:/bin/bash\ntoor:x:0:0::/root:/bin/bash\nsshd:x:110:65534::/run/sshd:/bin/false\n" +
		"limite:x:999:999::/:/bin/false\nnobody:x:65534:65534::/:/bin/false\nbia:x:1000:1000::/home/bia:/bin/false\n"
	if err := os.WriteFile(conta.ArquivoPasswd, []byte(passwd), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{"root", "toor", "sshd", "limite", "nobody", "naoexiste", "0", "", "-f"} {
		e := &execAnota{}
		NewSSHConnection(e).Kill(context.Background(), login)
		if len(e.chamadas) != 0 {
			t.Errorf("Kill(%q) rodou %v", login, e.chamadas)
		}
	}
	e := &execAnota{}
	NewSSHConnection(e).Kill(context.Background(), "bia")
	if want := [][]string{{"pkill", "-u", "1000", "sshd"}}; !reflect.DeepEqual(e.chamadas, want) {
		t.Errorf("Kill(bia): %v", e.chamadas)
	}

	os.Remove(conta.ArquivoPasswd)
	e = &execAnota{}
	NewSSHConnection(e).Kill(context.Background(), "bia")
	if len(e.chamadas) != 0 {
		t.Errorf("Kill sem passwd rodou %v", e.chamadas)
	}
}
