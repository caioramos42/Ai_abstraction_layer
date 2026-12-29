package gateway_test

// Testes de ponta a ponta com um IXC falso em 127.0.0.1. Nenhum sistema real é acessado.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"camada_abstracao/core"
	"camada_abstracao/domain"
	"camada_abstracao/ixc"
	"camada_abstracao/tools"
)

const (
	full    = "token-de-teste-completo-0123456789abcdef"
	limited = "token-de-teste-restrito-0123456789abcdef"
)

type env struct {
	url     string
	logs    *bytes.Buffer
	mu      sync.Mutex
	queries []map[string]string
}

func setup(t *testing.T, quoted bool, override string) *env {
	t.Helper()
	e := &env{logs: &bytes.Buffer{}}
	rows := map[string]string{
		"cliente":                    `{"id":"12","razao":"Maria Exemplo","fantasia":"","ativo":"S","senha":"segredo"}`,
		"cliente_contrato":           `{"id":"7","id_cliente":"12","contrato":"Fibra 500","status":"A","status_internet":"CA","token_assinatura_digital":"segredo"}`,
		"radusuarios":                `{"id":"2","id_cliente":"12","id_contrato":"7","login":"maria","ativo":"S","online":"N","senha":"segredo"}`,
		"radpop_radio_cliente_fibra": `{"id":"3","nome":"ONU","id_contrato":"7","id_login":"2","sinal_rx":"-20.1","senha_onu_cliente":"segredo"}`,
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q map[string]string
		_ = json.NewDecoder(r.Body).Decode(&q)
		e.mu.Lock()
		e.queries = append(e.queries, q)
		e.mu.Unlock()
		if override != "" {
			io.WriteString(w, override)
			return
		}
		row := rows[r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]]
		if !quoted {
			for _, n := range []string{"12", "7", "2", "3"} {
				row = strings.ReplaceAll(row, `:"`+n+`"`, `:`+n)
			}
		}
		io.WriteString(w, `{"total":"1","registros":[`+row+`]}`)
	}))
	t.Cleanup(fake.Close)
	repo, err := ixc.New(fake.URL, "token-falso", false)
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewRegistry()
	for _, tool := range tools.All(repo) {
		if err := reg.Register(tool); err != nil {
			t.Fatal(err)
		}
	}
	agents := core.Agents{{Name: "completo", Token: full, Tools: []string{"*"}}, {Name: "restrito", Token: limited, Tools: []string{"ixc_client_search"}}}
	if err := agents.Validate(); err != nil {
		t.Fatal(err)
	}
	gw := httptest.NewServer(core.NewHTTPHandler(core.NewExecutor(reg, slog.New(slog.NewJSONHandler(e.logs, nil))), agents))
	t.Cleanup(gw.Close)
	e.url = gw.URL
	return e
}

func (e *env) do(t *testing.T, method, path, token, body string, headers ...string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, e.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(out)
}

func (e *env) call(t *testing.T, name, input string) (int, string) {
	return e.do(t, "POST", "/call", full, `{"name":"`+name+`","input":`+input+`}`)
}

func TestToolsWithQuotedAndPlainNumbers(t *testing.T) {
	cases := map[string]string{
		"ixc_client_search":        `{"name":"Maria"}`,
		"ixc_contract_search":      `{"client_id":12}`,
		"ixc_raduser_search":       `{"login":"maria"}`,
		"ixc_fiber_client_search":  `{"contract_id":7}`,
		"ixc_diagnosticar_conexao": `{"login":"maria"}`,
	}
	for _, quoted := range []bool{true, false} {
		e := setup(t, quoted, "")
		for name, in := range cases {
			code, body := e.call(t, name, in)
			if code != 200 || strings.Contains(body, "segredo") {
				t.Fatalf("quoted=%v %s: %d %s", quoted, name, code, body)
			}
			if name != "ixc_fiber_client_search" && !strings.Contains(body, "Maria Exemplo") {
				t.Errorf("%s sem nome do cliente: %s", name, body)
			}
		}
	}
}

func TestDiagnosisFacts(t *testing.T) {
	e := setup(t, true, "")
	_, body := e.call(t, "ixc_diagnosticar_conexao", `{"contract_id":7}`)
	for _, want := range []string{"bloqueio automático", "offline", `"signal_rx":"-20.1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("faltou %q em %s", want, body)
		}
	}
	e = setup(t, true, "")
	e.call(t, "ixc_diagnosticar_conexao", `{"login":"maria"}`)
	if q := e.queries[0]; q["oper"] != "=" || q["query"] != "maria" {
		t.Errorf("diagnóstico deve buscar o login exato: %v", q)
	}
}

func TestContractNamesUseOneBatchQuery(t *testing.T) {
	e := setup(t, true, "")
	e.call(t, "ixc_contract_search", `{"client_id":12}`)
	if len(e.queries) != 2 || e.queries[1]["oper"] != "IN" {
		t.Fatalf("consultas: %v", e.queries)
	}
}

func TestInvalidInputDoesNotReachIXC(t *testing.T) {
	e := setup(t, true, "")
	for _, in := range []string{`{}`, `null`, `[]`, `{"id":0}`, `{"name":"%%%"}`, `{"name":"Ana","limit":0}`,
		`{"name":"Ana","limit":51}`, `{"id":1,"name":"Ana"}`, `{"id":1,"sql":"x"}`, `{"ID":1}`, `{"id":"1"}`} {
		if code, body := e.call(t, "ixc_client_search", in); code != 400 {
			t.Errorf("%s: %d %s", in, code, body)
		}
	}
	if len(e.queries) != 0 {
		t.Fatalf("IXC foi chamado: %v", e.queries)
	}
}

func TestAuthAndPermissions(t *testing.T) {
	e := setup(t, true, "")
	for _, path := range []string{"/tools", "/call", "/mcp"} {
		if code, _ := e.do(t, "POST", path, "errado", `{}`); code != 401 {
			t.Errorf("%s: %d", path, code)
		}
	}
	_, body := e.do(t, "GET", "/tools", limited, "")
	if strings.Contains(body, "contract_search") {
		t.Errorf("lista deveria ser filtrada: %s", body)
	}
	if code, _ := e.do(t, "POST", "/call", limited, `{"name":"ixc_contract_search","input":{"id":7}}`); code != 403 {
		t.Errorf("permissão: %d", code)
	}
}

func TestErrorsAreHiddenAndAuditHasNoNames(t *testing.T) {
	for _, override := range []string{`{"type":"error","message":"detalhe interno"}`, `<html>detalhe interno</html>`, `{}`} {
		e := setup(t, true, override)
		code, body := e.call(t, "ixc_client_search", `{"name":"Fulano"}`)
		if code != 502 || strings.Contains(body, "detalhe") || !strings.Contains(body, "ref ") {
			t.Errorf("%d %s", code, body)
		}
		if logs := e.logs.String(); strings.Contains(logs, "Fulano") || strings.Contains(logs, "detalhe") || !strings.Contains(logs, `"agent":"completo"`) {
			t.Errorf("auditoria: %s", logs)
		}
	}
}

func TestMCP(t *testing.T) {
	e := setup(t, true, "")
	rpc := func(body string) string { _, out := e.do(t, "POST", "/mcp", full, body); return out }
	checks := map[string]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`:                   `"protocolVersion":"2025-06-18"`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`:                                                             `ixc_diagnosticar_conexao`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ixc_client_search","arguments":{"id":12}}}`: `Maria Exemplo`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ixc_client_search","arguments":{}}}`:        `"isError":true`,
		`{"jsonrpc":"2.0","id":5,"method":"server/discover"}`:                                                        `-32601`,
	}
	for in, want := range checks {
		if out := rpc(in); !strings.Contains(out, want) {
			t.Errorf("%s → %s", in, out)
		}
	}
	if code, _ := e.do(t, "POST", "/mcp", full, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Errorf("notificação: %d", code)
	}
	if code, _ := e.do(t, "POST", "/mcp", full, `{}`, "Origin", "http://exemplo.test"); code != 403 {
		t.Errorf("origem: %d", code)
	}
}

func TestCancelAndTransportRules(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo, _ := ixc.New("http://127.0.0.1:1", "x", false)
	if _, err := repo.Clients(ctx, domain.Filter{By: domain.ByID, ID: 1}, domain.Page{Number: 1, Size: 1}); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Errorf("cancelamento: %v", err)
	}
	if _, err := ixc.New("http://ixc.exemplo.test", "x", false); err == nil {
		t.Error("HTTP remoto deveria ser recusado")
	}
	if err := (core.Agents{{Name: "a", Token: "TROQUE-por-um-token-aleatorio-bem-grande"}}).Validate(); err == nil {
		t.Error("token de exemplo deveria ser recusado")
	}
}
