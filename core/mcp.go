package core

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
)

// MCP mínimo sobre Streamable HTTP, sem sessão, com o handshake "initialize"
// (revisões até 2025-11-25). Para a revisão 2026-07-28 nativa, troque pelo SDK oficial.
var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

type rpcRequest struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func rpcError(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	reply(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}})
}

func mcpHandler(executor *Executor) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Agentes são processos de servidor: chamadas vindas de navegador são recusadas.
		if r.Header.Get("Origin") != "" {
			fail(w, http.StatusForbidden, "origem não permitida")
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			fail(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var req rpcRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || req.Version != "2.0" {
			rpcError(w, nil, -32600, "requisição inválida")
			return
		}
		if req.ID == nil { // notificação
			w.WriteHeader(http.StatusAccepted)
			return
		}
		ok := func(result any) {
			reply(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		}

		switch req.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(req.Params, &p)
			if !slices.Contains(mcpVersions, p.ProtocolVersion) {
				p.ProtocolVersion = mcpVersions[0]
			}
			ok(map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]string{"name": "ixc-gateway", "version": "0.2.0"}})
		case "ping":
			ok(map[string]any{})
		case "tools/list":
			list := []map[string]any{}
			for _, t := range executor.Tools(r.Context()) {
				list = append(list, map[string]any{"name": t.Name(), "description": t.Description(),
					"inputSchema": t.InputSchema(), "annotations": map[string]bool{"readOnlyHint": true}})
			}
			ok(map[string]any{"tools": list})
		case "tools/call":
			var p struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
				rpcError(w, req.ID, -32602, "parâmetros inválidos")
				return
			}
			result, err := executor.Execute(r.Context(), p.Name, p.Arguments)
			text, isError := []byte(nil), err != nil
			if err == nil {
				text, err = json.Marshal(result)
			}
			if err != nil {
				text, isError = []byte(err.Error()), true
			}
			ok(map[string]any{"content": []map[string]string{{"type": "text", "text": string(text)}}, "isError": isError})
		default:
			rpcError(w, req.ID, -32601, "método não suportado")
		}
	})
}
