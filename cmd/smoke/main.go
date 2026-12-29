// Command smoke testa as pesquisas em um IXC real, somente leitura.
// Mostra apenas totais e nomes dos campos preenchidos, nunca os valores.
//
//	go run ./cmd/smoke -cliente 123
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"camada_abstracao/core"
	"camada_abstracao/ixc"
	"camada_abstracao/tools"
)

func filled(m map[string]any) string {
	keys := []string{}
	for k, v := range m {
		if s, ok := v.(map[string]any); ok && (s["code"] == "" || s["label"] == "desconhecido") {
			k += "(vazio ou desconhecido)"
		}
		if v != "" && v != float64(0) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return strings.Join(keys, ",")
}

func main() {
	client := flag.Int("cliente", 0, "ID de um cliente de teste")
	flag.Parse()
	if *client < 1 {
		log.Fatal("informe -cliente ID")
	}
	repo, err := ixc.New(os.Getenv("IXC_HOST"), os.Getenv("IXC_TOKEN"), os.Getenv("IXC_ALLOW_INSECURE_HTTP") == "true")
	if err != nil {
		log.Fatal(err)
	}
	byName := map[string]core.Tool{}
	for _, t := range tools.All(repo) {
		byName[t.Name()] = t
	}
	failed := false

	// run executa uma pesquisa e devolve o primeiro item.
	run := func(name, key string, value any) map[string]any {
		label := fmt.Sprintf("%-26s %-12s", name, key)
		if value == nil || value == "" || value == float64(0) {
			fmt.Println(label, "PULADO (sem dado para o filtro)")
			return nil
		}
		in := map[string]any{key: value}
		if name != "ixc_diagnosticar_conexao" {
			in["limit"] = 1
		}
		raw, _ := json.Marshal(in)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		result, err := byName[name].Execute(ctx, raw)
		if err != nil {
			failed = true
			fmt.Println(label, "ERRO", err)
			return nil
		}
		b, _ := json.Marshal(result)
		var out struct {
			Items       []map[string]any `json:"items"`
			Total       int              `json:"total"`
			Connections []map[string]any `json:"connections"`
			Warnings    []string         `json:"warnings"`
		}
		_ = json.Unmarshal(b, &out)
		if name == "ixc_diagnosticar_conexao" {
			fmt.Println(label, "OK conexões:", len(out.Connections), "avisos:", len(out.Warnings))
			return nil
		}
		if len(out.Items) == 0 {
			fmt.Println(label, "OK sem resultados")
			return nil
		}
		fmt.Println(label, "OK total:", out.Total, "campos:", filled(out.Items[0]))
		return out.Items[0]
	}

	c := run("ixc_client_search", "id", *client)
	run("ixc_client_search", "name", c["name"])
	k := run("ixc_contract_search", "client_id", *client)
	run("ixc_contract_search", "id", k["id"])
	run("ixc_contract_search", "contract", k["contract"])
	l := run("ixc_raduser_search", "client_id", *client)
	run("ixc_raduser_search", "id", l["id"])
	run("ixc_raduser_search", "contract_id", k["id"])
	run("ixc_raduser_search", "login", l["login"])
	f := run("ixc_fiber_client_search", "contract_id", k["id"])
	run("ixc_fiber_client_search", "id", f["id"])
	run("ixc_fiber_client_search", "login_id", l["id"])
	run("ixc_fiber_client_search", "name", f["name"])
	run("ixc_diagnosticar_conexao", "client_id", *client)
	run("ixc_diagnosticar_conexao", "contract_id", k["id"])
	run("ixc_diagnosticar_conexao", "login", l["login"])
	if failed {
		os.Exit(1)
	}
}
