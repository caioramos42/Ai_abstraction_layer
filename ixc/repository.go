package ixc

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"camada_abstracao/domain"

	"github.com/caioramos42/ORM_IXC_GOLang/enums"
	"github.com/caioramos42/ORM_IXC_GOLang/model/searchUtils"
)

var _ domain.Repository = (*Repository)(nil)

// record aceita valores com ou sem aspas, como o IXC os devolver.
type record map[string]any

func (r record) str(key string) string {
	switch v := r[key].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	}
	return ""
}

func (r record) num(key string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.str(key)))
	return n
}

type table string

func (t table) GetTable() string { return string(t) }

const (
	clients   table = "cliente"
	contracts table = "cliente_contrato"
	logins    table = "radusuarios"
	fibers    table = "radpop_radio_cliente_fibra"
)

// columns é a lista de filtros permitidos em cada tabela.
var columns = map[table]map[domain.Field]string{
	clients:   {domain.ByID: "id", domain.ByName: "razao"},
	contracts: {domain.ByID: "id", domain.ByClientID: "id_cliente", domain.ByContractNumber: "contrato"},
	logins:    {domain.ByID: "id", domain.ByClientID: "id_cliente", domain.ByContractID: "id_contrato", domain.ByLogin: "login"},
	fibers:    {domain.ByID: "id", domain.ByContractID: "id_contrato", domain.ByLoginID: "id_login", domain.ByName: "nome"},
}

func (r *Repository) find(ctx context.Context, t table, f domain.Filter, p domain.Page) ([]record, int, error) {
	column, ok := columns[t][f.By]
	if !ok {
		return nil, 0, fmt.Errorf("filtro não suportado em %s", t)
	}
	value, op := any(f.ID), enums.EQUALS
	switch f.By {
	case domain.ByName, domain.ByLogin, domain.ByContractNumber:
		value = f.Text
		if !f.Exact {
			value, op = "%"+f.Text+"%", enums.LIKE
		}
	}
	return r.list(ctx, searchUtils.NewSearchModel(column, []any{value}, op, t, "id", p.Size, p.Number, enums.ASC, nil))
}

func convert[T any](rows []record, total int, err error, f func(record) T) (domain.Result[T], error) {
	if err != nil {
		return domain.Result[T]{}, err
	}
	items := make([]T, 0, len(rows))
	for _, row := range rows {
		items = append(items, f(row))
	}
	return domain.Result[T]{Items: items, Total: total}, nil
}

func status(code string, labels map[string]string) domain.Status {
	label, ok := labels[code]
	if !ok {
		label = "desconhecido"
	}
	return domain.Status{Code: code, Label: label}
}

var (
	yesNo          = map[string]string{"S": "sim", "N": "não"}
	onlineStatus   = map[string]string{"S": "online", "N": "offline", "SS": "sem status"}
	contractStatus = map[string]string{"P": "pré-contrato", "A": "ativo", "I": "inativo", "N": "negativado", "D": "desistiu"}
	internetStatus = map[string]string{"A": "ativo", "D": "desativado", "CM": "bloqueio manual", "CA": "bloqueio automático", "FA": "financeiro em atraso", "AA": "aguardando assinatura"}
)

func (r *Repository) Clients(ctx context.Context, f domain.Filter, p domain.Page) (domain.Result[domain.Client], error) {
	rows, total, err := r.find(ctx, clients, f, p)
	return convert(rows, total, err, func(x record) domain.Client {
		return domain.Client{ID: x.num("id"), Name: x.str("razao"), Status: status(x.str("ativo"), yesNo),
			Phone: x.str("telefone_celular"), Email: x.str("email")}
	})
}

// ClientNames resolve vários nomes em uma única consulta.
func (r *Repository) ClientNames(ctx context.Context, ids []int) (map[int]string, error) {
	names := map[int]string{}
	if len(ids) == 0 {
		return names, nil
	}
	list := make([]string, len(ids))
	for i, id := range ids {
		list[i] = strconv.Itoa(id)
	}
	rows, _, err := r.list(ctx, searchUtils.NewSearchModel("id", []any{strings.Join(list, ",")}, enums.IN, clients, "id", len(ids), 1, enums.ASC, nil))
	if err != nil {
		return nil, err
	}
	for _, x := range rows {
		name := x.str("fantasia")
		if name == "" {
			name = x.str("razao")
		}
		names[x.num("id")] = name
	}
	return names, nil
}

func (r *Repository) Contracts(ctx context.Context, f domain.Filter, p domain.Page) (domain.Result[domain.Contract], error) {
	rows, total, err := r.find(ctx, contracts, f, p)
	return convert(rows, total, err, func(x record) domain.Contract {
		return domain.Contract{ID: x.num("id"), ClientID: x.num("id_cliente"), Number: x.str("contrato"),
			Status:         status(x.str("status"), contractStatus),
			InternetStatus: status(x.str("status_internet"), internetStatus),
			StartDate:      x.str("data")}
	})
}

func (r *Repository) Logins(ctx context.Context, f domain.Filter, p domain.Page) (domain.Result[domain.Login], error) {
	rows, total, err := r.find(ctx, logins, f, p)
	return convert(rows, total, err, func(x record) domain.Login {
		return domain.Login{ID: x.num("id"), ClientID: x.num("id_cliente"), ContractID: x.num("id_contrato"),
			Login: x.str("login"), Active: status(x.str("ativo"), yesNo), Online: status(x.str("online"), onlineStatus),
			IP: x.str("ip"), MAC: x.str("mac")}
	})
}

func (r *Repository) Fibers(ctx context.Context, f domain.Filter, p domain.Page) (domain.Result[domain.Fiber], error) {
	rows, total, err := r.find(ctx, fibers, f, p)
	return convert(rows, total, err, func(x record) domain.Fiber {
		return domain.Fiber{ID: x.num("id"), Name: x.str("nome"), ContractID: x.num("id_contrato"), LoginID: x.num("id_login"),
			MAC: x.str("mac"), SignalRX: x.str("sinal_rx"), SignalTX: x.str("sinal_tx"), SignalDate: x.str("data_sinal"),
			LastDropCause: x.str("causa_ultima_queda"), ManagementIP: x.str("ip_gerencia")}
	})
}
