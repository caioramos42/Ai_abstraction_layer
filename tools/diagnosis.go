package tools

import (
	"context"
	"fmt"
	"slices"

	"camada_abstracao/core"
	"camada_abstracao/domain"
)

const maxContracts = 5

type connection struct {
	Contract     domain.Contract `json:"contract"`
	Logins       []domain.Login  `json:"logins"`
	Fiber        []domain.Fiber  `json:"fiber"`
	Observations []string        `json:"observations"`
}

type report struct {
	Client      *domain.ClientRef `json:"client,omitempty"`
	Connections []connection      `json:"connections"`
	Warnings    []string          `json:"warnings,omitempty"`
}

func diagnosis(repo domain.Repository) core.Tool {
	return tool{name: "ixc_diagnosticar_conexao", keys: []string{"client_id", "contract_id", "login"},
		description: "Reúne contrato, bloqueio, login online/offline e sinal da fibra. Use primeiro em casos de \"sem internet\". O login deve ser o completo.",
		run: func(ctx context.Context, f domain.Filter, _ domain.Page) (any, error) {
			return diagnose(ctx, repo, f)
		}}
}

// diagnose só relata fatos; não estima limites de sinal nem causa provável.
func diagnose(ctx context.Context, repo domain.Repository, f domain.Filter) (report, error) {
	out := report{Connections: []connection{}}
	contractFilters := []domain.Filter{f}

	switch f.By {
	case domain.ByContractID:
		contractFilters[0].By = domain.ByID
	case domain.ByLogin:
		f.Exact = true
		found, err := repo.Logins(ctx, f, domain.Page{Number: 1, Size: maxContracts})
		if err != nil {
			return out, err
		}
		contractFilters = nil
		for _, l := range found.Items {
			if l.ContractID > 0 {
				contractFilters = append(contractFilters, domain.Filter{By: domain.ByID, ID: l.ContractID})
			}
		}
		if len(contractFilters) == 0 {
			out.Warnings = append(out.Warnings, "login não encontrado ou sem contrato vinculado")
		}
	}

	contracts := []domain.Contract{}
	for _, cf := range contractFilters {
		r, err := repo.Contracts(ctx, cf, domain.Page{Number: 1, Size: maxContracts})
		if err != nil {
			return out, err
		}
		if r.Total > maxContracts {
			out.Warnings = append(out.Warnings, fmt.Sprintf("há %d contratos; exibindo %d. Consulte por contract_id", r.Total, maxContracts))
		}
		for _, c := range r.Items {
			if !slices.ContainsFunc(contracts, func(x domain.Contract) bool { return x.ID == c.ID }) {
				contracts = append(contracts, c)
			}
		}
	}
	if len(contracts) == 0 {
		out.Warnings = append(out.Warnings, "nenhum contrato encontrado")
		return out, nil
	}

	all := domain.Page{Number: 1, Size: maxLimit}
	for _, c := range contracts {
		logins, err := repo.Logins(ctx, domain.Filter{By: domain.ByContractID, ID: c.ID}, all)
		if err != nil {
			return out, err
		}
		fiber, err := repo.Fibers(ctx, domain.Filter{By: domain.ByContractID, ID: c.ID}, all)
		if err != nil {
			return out, err
		}
		if logins.Total > len(logins.Items) || fiber.Total > len(fiber.Items) {
			out.Warnings = append(out.Warnings, fmt.Sprintf("contrato %d: lista de logins ou fibra incompleta", c.ID))
		}
		out.Connections = append(out.Connections, connection{c, logins.Items, fiber.Items, observe(c, logins.Items, fiber.Items)})
	}

	id := contracts[0].ClientID
	if names, err := repo.ClientNames(ctx, []int{id}); err != nil {
		out.Warnings = append(out.Warnings, "não foi possível obter o nome do cliente")
	} else if name, ok := names[id]; ok {
		out.Client = &domain.ClientRef{ID: id, Name: name}
	}
	return out, nil
}

func observe(c domain.Contract, logins []domain.Login, fiber []domain.Fiber) []string {
	notes := []string{}
	if c.Status.Code != "A" {
		notes = append(notes, "situação do contrato: "+c.Status.Label)
	}
	if c.InternetStatus.Code != "A" {
		notes = append(notes, "acesso à internet: "+c.InternetStatus.Label)
	}
	if len(logins) == 0 {
		notes = append(notes, "nenhum login vinculado ao contrato")
	}
	for _, l := range logins {
		if l.Active.Code != "S" {
			notes = append(notes, fmt.Sprintf("login %d não está ativo", l.ID))
		}
		if l.Online.Code != "S" {
			notes = append(notes, fmt.Sprintf("login %d: %s", l.ID, l.Online.Label))
		}
	}
	if len(fiber) == 0 {
		notes = append(notes, "sem registro de fibra para o contrato")
	}
	return notes
}
