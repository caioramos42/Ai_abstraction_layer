// Package domain descreve o que o agente enxerga, sem depender do IXC ou da ORM.
package domain

import "context"

type Status struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type Client struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status Status `json:"status"`
	Phone  string `json:"phone,omitempty"`
	Email  string `json:"email,omitempty"`
}

type ClientRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Contract struct {
	ID             int        `json:"id"`
	ClientID       int        `json:"client_id"`
	Number         string     `json:"contract"`
	Status         Status     `json:"status"`
	InternetStatus Status     `json:"status_internet"`
	StartDate      string     `json:"start_date,omitempty"`
	Client         *ClientRef `json:"client,omitempty"`
}

type Login struct {
	ID         int        `json:"id"`
	ClientID   int        `json:"client_id"`
	ContractID int        `json:"contract_id,omitempty"`
	Login      string     `json:"login"`
	Active     Status     `json:"active"`
	Online     Status     `json:"online"`
	IP         string     `json:"ip,omitempty"`
	MAC        string     `json:"mac,omitempty"`
	Client     *ClientRef `json:"client,omitempty"`
}

type Fiber struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	ContractID    int    `json:"contract_id,omitempty"`
	LoginID       int    `json:"login_id,omitempty"`
	MAC           string `json:"mac,omitempty"`
	SignalRX      string `json:"signal_rx,omitempty"`
	SignalTX      string `json:"signal_tx,omitempty"`
	SignalDate    string `json:"signal_date,omitempty"`
	LastDropCause string `json:"last_drop_cause,omitempty"`
	ManagementIP  string `json:"management_ip,omitempty"`
}

// Filter é um filtro fechado: o agente nunca escolhe tabela, campo SQL ou operador.
type Filter struct {
	By    Field
	ID    int
	Text  string
	Exact bool
}

type Field int

const (
	ByID Field = iota + 1
	ByClientID
	ByContractID
	ByLoginID
	ByName
	ByLogin
	ByContractNumber
)

type Page struct{ Number, Size int }

type Result[T any] struct {
	Items []T
	Total int
}

type Repository interface {
	Clients(context.Context, Filter, Page) (Result[Client], error)
	ClientNames(context.Context, []int) (map[int]string, error)
	Contracts(context.Context, Filter, Page) (Result[Contract], error)
	Logins(context.Context, Filter, Page) (Result[Login], error)
	Fibers(context.Context, Filter, Page) (Result[Fiber], error)
}
