package gateway_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Toda requisição de toda pesquisa deve ser uma listagem.
func TestSearchesAreReadOnly(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.Header.Get("ixcsoft")+" "+r.URL.Path)
		mu.Unlock()
		w.Write([]byte(`{"total":"1","registros":[{"id":"7","id_cliente":"7","id_contrato":"7","razao":"Maria","contrato":"Fibra","login":"maria","nome":"ONU"}]}`))
	}))
	defer fake.Close()

	cmd := exec.Command("go", "run", "./cmd/smoke", "-cliente", "7")
	cmd.Env = append(os.Environ(), "IXC_HOST="+fake.URL, "IXC_TOKEN=falso")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || strings.Contains(string(out), "PULADO") || strings.Contains(string(out), "Maria") {
		t.Fatalf("smoke: %v", err)
	}

	allowed := []string{}
	for _, table := range []string{"cliente", "cliente_contrato", "radusuarios", "radpop_radio_cliente_fibra"} {
		allowed = append(allowed, "POST listar /webservice/v1/"+table)
	}
	for _, s := range seen {
		if !slices.Contains(allowed, s) {
			t.Errorf("requisição não permitida: %s", s)
		}
	}
	t.Logf("%d requisições, todas verificadas", len(seen))
}
