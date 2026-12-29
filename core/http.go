package core

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type callRequest struct {
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type toolInfo struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

// NewHTTPHandler expõe /tools, /call e /mcp, todos autenticados.
func NewHTTPHandler(executor *Executor, agents Agents) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tools", func(w http.ResponseWriter, r *http.Request) {
		items := []toolInfo{}
		for _, t := range executor.Tools(r.Context()) {
			items = append(items, toolInfo{t.Name(), t.Description(), t.InputSchema()})
		}
		reply(w, http.StatusOK, map[string]any{"tools": items})
	})
	mux.HandleFunc("POST /call", func(w http.ResponseWriter, r *http.Request) {
		decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		var req callRequest
		if err := decoder.Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		if strings.TrimSpace(req.Name) == "" || len(req.Input) == 0 {
			fail(w, http.StatusBadRequest, "name e input são obrigatórios")
			return
		}
		result, err := executor.Execute(r.Context(), req.Name, req.Input)
		var bad InputError
		switch {
		case errors.Is(err, ErrDenied):
			fail(w, http.StatusForbidden, err.Error())
		case errors.As(err, &bad):
			fail(w, http.StatusBadRequest, err.Error())
		case err != nil:
			fail(w, http.StatusBadGateway, err.Error())
		default:
			reply(w, http.StatusOK, map[string]any{"result": result})
		}
	})
	mux.Handle("/mcp", mcpHandler(executor))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent, ok := agents.authenticate(r.Header.Get("Authorization"))
		if !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			fail(w, http.StatusUnauthorized, "não autorizado")
			return
		}
		user := r.Header.Get("X-Usuario")
		if len(user) > 80 {
			user = user[:80]
		}
		mux.ServeHTTP(w, r.WithContext(withCaller(r.Context(), caller{agent, user})))
	})
}
