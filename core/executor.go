package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

// Executor aplica permissão, auditoria e ocultação de erros para HTTP e MCP.
type Executor struct {
	registry *Registry
	log      *slog.Logger
}

func NewExecutor(registry *Registry, log *slog.Logger) *Executor {
	return &Executor{registry: registry, log: log}
}

// Tools lista somente o que o agente pode usar.
func (e *Executor) Tools(ctx context.Context) []Tool {
	agent := callerFrom(ctx).agent
	return slices.DeleteFunc(e.registry.List(), func(t Tool) bool { return !agent.Can(t.Name()) })
}

func (e *Executor) Execute(ctx context.Context, name string, input json.RawMessage) (result any, err error) {
	c := callerFrom(ctx)
	start := time.Now()
	ids, keys := auditInput(input)
	defer func() {
		attrs := []any{"agent", c.agent.Name, "user", c.user, "tool", name, "ids", ids, "filters", keys,
			"ms", time.Since(start).Milliseconds(), "ok", err == nil}
		var bad InputError
		if err != nil && !errors.Is(err, ErrDenied) && !errors.As(err, &bad) {
			b := make([]byte, 6)
			_, _ = rand.Read(b)
			ref := hex.EncodeToString(b)
			attrs = append(attrs, "ref", ref, "error", err.Error())
			err = fmt.Errorf("falha ao consultar o sistema (ref %s)", ref)
		}
		e.log.Info("tool_call", attrs...)
	}()

	tool, ok := e.registry.Get(name)
	if !ok || !c.agent.Can(name) {
		return nil, ErrDenied
	}
	return tool.Execute(ctx, input)
}

// auditInput registra IDs numéricos e nomes dos filtros, nunca textos pessoais.
func auditInput(input json.RawMessage) (map[string]int, []string) {
	var m map[string]any
	_ = json.Unmarshal(input, &m)
	ids, keys := map[string]int{}, []string{}
	for _, k := range []string{"id", "client_id", "contract_id", "login_id", "name", "login", "contract", "page", "limit"} {
		if v, ok := m[k]; ok {
			keys = append(keys, k)
			if n, isNum := v.(float64); isNum {
				ids[k] = int(n)
			}
		}
	}
	return ids, keys
}
