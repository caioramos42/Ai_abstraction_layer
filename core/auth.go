package core

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Agent struct {
	Name  string   `json:"name"`
	Token string   `json:"token"`
	Tools []string `json:"tools"` // "*" libera todas
}

func (a Agent) Can(tool string) bool {
	return slices.Contains(a.Tools, "*") || slices.Contains(a.Tools, tool)
}

type Agents []Agent

func (as Agents) Validate() error {
	if len(as) == 0 {
		return errors.New("nenhum agente configurado")
	}
	seen := map[string]bool{}
	for _, a := range as {
		if a.Name == "" || len(a.Token) < 32 || strings.HasPrefix(a.Token, "TROQUE") || seen[a.Token] {
			return fmt.Errorf("agente %q: informe nome e um token único e aleatório com 32+ caracteres", a.Name)
		}
		seen[a.Token] = true
	}
	return nil
}

func (as Agents) authenticate(header string) (Agent, bool) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	got := sha256.Sum256([]byte(token))
	var found Agent
	match := false
	for _, a := range as {
		want := sha256.Sum256([]byte(a.Token))
		if subtle.ConstantTimeCompare(got[:], want[:]) == 1 {
			found, match = a, true
		}
	}
	return found, ok && match
}

type caller struct {
	agent Agent
	user  string
}

type callerKey struct{}

func withCaller(ctx context.Context, c caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

func callerFrom(ctx context.Context) caller {
	c, _ := ctx.Value(callerKey{}).(caller)
	return c
}
