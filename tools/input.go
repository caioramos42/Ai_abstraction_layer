// Package tools contém as ferramentas oferecidas ao agente.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"camada_abstracao/core"
	"camada_abstracao/domain"
)

const (
	defaultLimit = 10
	maxLimit     = 50
	maxPage      = 1000
)

type input struct {
	ID         *int    `json:"id"`
	ClientID   *int    `json:"client_id"`
	ContractID *int    `json:"contract_id"`
	LoginID    *int    `json:"login_id"`
	Name       *string `json:"name"`
	Login      *string `json:"login"`
	Contract   *string `json:"contract"`
	Page       *int    `json:"page"`
	Limit      *int    `json:"limit"`
}

var fields = []struct {
	key   string
	field domain.Field
	num   func(input) *int
	text  func(input) *string
}{
	{key: "id", field: domain.ByID, num: func(i input) *int { return i.ID }},
	{key: "client_id", field: domain.ByClientID, num: func(i input) *int { return i.ClientID }},
	{key: "contract_id", field: domain.ByContractID, num: func(i input) *int { return i.ContractID }},
	{key: "login_id", field: domain.ByLoginID, num: func(i input) *int { return i.LoginID }},
	{key: "name", field: domain.ByName, text: func(i input) *string { return i.Name }},
	{key: "login", field: domain.ByLogin, text: func(i input) *string { return i.Login }},
	{key: "contract", field: domain.ByContractNumber, text: func(i input) *string { return i.Contract }},
}

// parse rejeita campos desconhecidos e exige exatamente um filtro.
func parse(raw json.RawMessage, paged bool, allowed []string) (domain.Filter, domain.Page, error) {
	var filter domain.Filter
	page := domain.Page{Number: 1, Size: defaultLimit}

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return filter, page, core.Invalid("a entrada deve ser um objeto JSON")
	}
	valid := map[string]bool{"page": paged, "limit": paged}
	for _, k := range allowed {
		valid[k] = true
	}
	for k := range keys {
		if !valid[k] {
			return filter, page, core.Invalid("campo não aceito: %q", k)
		}
	}
	var in input
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return filter, page, core.Invalid("tipo de campo inválido")
	}

	count := 0
	for _, f := range fields {
		if f.num != nil {
			if v := f.num(in); v != nil {
				if *v < 1 {
					return filter, page, core.Invalid("%s deve ser positivo", f.key)
				}
				filter, count = domain.Filter{By: f.field, ID: *v}, count+1
			}
		} else if v := f.text(in); v != nil {
			// Curingas são removidos para que "%%%" não liste a base inteira.
			s := strings.TrimSpace(strings.NewReplacer("%", "", "_", " ").Replace(*v))
			if f.field == domain.ByLogin {
				s = strings.TrimSpace(strings.ReplaceAll(*v, "%", ""))
			}
			if n := utf8.RuneCountInString(s); n < 3 || n > 100 {
				return filter, page, core.Invalid("%s deve ter de 3 a 100 caracteres", f.key)
			}
			filter, count = domain.Filter{By: f.field, Text: s}, count+1
		}
	}
	if count != 1 {
		return filter, page, core.Invalid("informe exatamente um filtro: %s", strings.Join(allowed, ", "))
	}
	if in.Limit != nil {
		if *in.Limit < 1 || *in.Limit > maxLimit {
			return filter, page, core.Invalid("limit deve estar entre 1 e %d", maxLimit)
		}
		page.Size = *in.Limit
	}
	if in.Page != nil {
		if *in.Page < 1 || *in.Page > maxPage {
			return filter, page, core.Invalid("page deve estar entre 1 e %d", maxPage)
		}
		page.Number = *in.Page
	}
	return filter, page, nil
}

func schema(paged bool, keys []string) json.RawMessage {
	props := map[string]any{}
	for _, f := range fields {
		for _, k := range keys {
			if k != f.key {
				continue
			}
			if f.num != nil {
				props[k] = map[string]any{"type": "integer", "minimum": 1}
			} else {
				props[k] = map[string]any{"type": "string", "minLength": 3, "maxLength": 100}
			}
		}
	}
	if paged {
		props["limit"] = map[string]any{"type": "integer", "minimum": 1, "maximum": maxLimit, "default": defaultLimit}
		props["page"] = map[string]any{"type": "integer", "minimum": 1, "maximum": maxPage, "default": 1}
	}
	raw, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "additionalProperties": false})
	return raw
}

type tool struct {
	name, description string
	keys              []string
	paged             bool
	run               func(context.Context, domain.Filter, domain.Page) (any, error)
}

func (t tool) Name() string { return t.name }
func (t tool) Description() string {
	return t.description + " Informe exatamente um filtro: " + strings.Join(t.keys, ", ") + "."
}
func (t tool) InputSchema() json.RawMessage { return schema(t.paged, t.keys) }
func (t tool) Execute(ctx context.Context, raw json.RawMessage) (any, error) {
	filter, page, err := parse(raw, t.paged, t.keys)
	if err != nil {
		return nil, err
	}
	return t.run(ctx, filter, page)
}
