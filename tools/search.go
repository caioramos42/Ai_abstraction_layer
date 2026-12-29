package tools

import (
	"context"
	"slices"

	"camada_abstracao/core"
	"camada_abstracao/domain"
)

type list[T any] struct {
	Items    []T      `json:"items"`
	Page     int      `json:"page"`
	Total    int      `json:"total"`
	HasMore  bool     `json:"has_more"`
	Warnings []string `json:"warnings,omitempty"`
}

func paged[T any](r domain.Result[T], p domain.Page) list[T] {
	return list[T]{Items: r.Items, Page: p.Number, Total: r.Total, HasMore: p.Number*p.Size < r.Total}
}

// attachNames busca os nomes em lote. Uma falha aqui vira aviso, sem perder o resultado.
func attachNames[T any](ctx context.Context, repo domain.Repository, out *list[T], id func(T) int, set func(*T, *domain.ClientRef)) {
	ids := []int{}
	for _, item := range out.Items {
		if n := id(item); n > 0 && !slices.Contains(ids, n) {
			ids = append(ids, n)
		}
	}
	names, err := repo.ClientNames(ctx, ids)
	if err != nil {
		out.Warnings = append(out.Warnings, "não foi possível obter os nomes dos clientes")
		return
	}
	for i := range out.Items {
		n := id(out.Items[i])
		if name, ok := names[n]; ok {
			set(&out.Items[i], &domain.ClientRef{ID: n, Name: name})
		}
	}
}

// All devolve todas as ferramentas.
func All(repo domain.Repository) []core.Tool {
	return []core.Tool{
		tool{name: "ixc_client_search", paged: true, keys: []string{"id", "name"},
			description: "Busca clientes por ID ou trecho do nome/razão social.",
			run: func(ctx context.Context, f domain.Filter, p domain.Page) (any, error) {
				r, err := repo.Clients(ctx, f, p)
				if err != nil {
					return nil, err
				}
				return paged(r, p), nil
			}},
		tool{name: "ixc_contract_search", paged: true, keys: []string{"id", "client_id", "contract"},
			description: "Busca contratos, com situação do contrato e do acesso à internet.",
			run: func(ctx context.Context, f domain.Filter, p domain.Page) (any, error) {
				r, err := repo.Contracts(ctx, f, p)
				if err != nil {
					return nil, err
				}
				out := paged(r, p)
				attachNames(ctx, repo, &out, func(c domain.Contract) int { return c.ClientID },
					func(c *domain.Contract, ref *domain.ClientRef) { c.Client = ref })
				return out, nil
			}},
		tool{name: "ixc_raduser_search", paged: true, keys: []string{"id", "client_id", "contract_id", "login"},
			description: "Busca logins RADIUS e se estão online. Não retorna senhas.",
			run: func(ctx context.Context, f domain.Filter, p domain.Page) (any, error) {
				r, err := repo.Logins(ctx, f, p)
				if err != nil {
					return nil, err
				}
				out := paged(r, p)
				attachNames(ctx, repo, &out, func(l domain.Login) int { return l.ClientID },
					func(l *domain.Login, ref *domain.ClientRef) { l.Client = ref })
				return out, nil
			}},
		tool{name: "ixc_fiber_client_search", paged: true, keys: []string{"id", "contract_id", "login_id", "name"},
			description: "Busca registros de fibra (ONU), com sinal e última queda.",
			run: func(ctx context.Context, f domain.Filter, p domain.Page) (any, error) {
				r, err := repo.Fibers(ctx, f, p)
				if err != nil {
					return nil, err
				}
				return paged(r, p), nil
			}},
		diagnosis(repo),
	}
}
