# Camada de abstração para IXC

Gateway em Go que oferece consultas do IXC a agentes de IA, por HTTP ou MCP. **Somente leitura.**

## Configuração

1. Copie `agents.example.json` para `agents.json` e troque o token (ex.: `openssl rand -hex 32`).
2. Defina as variáveis de `.env.example` no ambiente. O programa não lê `.env` sozinho.
3. `go run ./cmd/gateway`

O gateway escuta em `127.0.0.1:8080` por padrão. Para outra máquina, coloque um proxy com TLS na frente.
`IXC_HOST` deve usar HTTPS (ou defina `IXC_ALLOW_INSECURE_HTTP=true`, sabendo que o token trafega sem cifra).
Use no IXC um usuário de API próprio, com o mínimo de permissões.

## Ferramentas

| Nome | Filtros (exatamente um) |
| --- | --- |
| `ixc_diagnosticar_conexao` | `client_id`, `contract_id`, `login` (completo) |
| `ixc_client_search` | `id`, `name` |
| `ixc_contract_search` | `id`, `client_id`, `contract` |
| `ixc_raduser_search` | `id`, `client_id`, `contract_id`, `login` |
| `ixc_fiber_client_search` | `id`, `contract_id`, `login_id`, `name` |

Buscas aceitam `limit` (1 a 50) e `page`, e devolvem `items`, `page`, `total` e `has_more`.
Situações vêm como `{"code": "CA", "label": "bloqueio automático"}`.

## API

Todas as rotas exigem `Authorization: Bearer <token>`. O cabeçalho opcional `X-Usuario` vai para a
auditoria (é declarado pelo agente, não verificado).

- `GET /tools`: ferramentas liberadas para o agente.
- `POST /call`: `{"name": "ixc_diagnosticar_conexao", "input": {"contract_id": 456}}`
- `POST /mcp`: MCP (Streamable HTTP, handshake `initialize`, até a revisão 2025-11-25).

## Mudanças incompatíveis com a versão anterior

- Autenticação obrigatória.
- `result` das buscas passou de lista para objeto com `items`.
- Status passaram de texto para `code`/`label`.
- É aceito exatamente um filtro; campos desconhecidos são rejeitados.

## Conferir em homologação

- Login e número de contrato usam `%valor%` (antes `@%valor%`).
- Os rótulos de `status` do contrato (P, A, I, N, D).
- Os nomes `data_sinal` e `causa_ultima_queda` e o formato das respostas da sua instalação.

## Testes

`go test ./...` usa apenas um IXC falso em `127.0.0.1`.

Teste somente leitura em um IXC real (usa `IXC_HOST` e `IXC_TOKEN` do ambiente, não mostra valores):

```
go run ./cmd/smoke -cliente ID_DE_TESTE
```

## Estrutura

- `domain`: tipos e interface `Repository`, sem detalhes do IXC.
- `ixc`: adaptador do webservice.
- `tools`: ferramentas e diagnóstico.
- `core`: autenticação, permissões, auditoria, HTTP e MCP.

## Ainda não implementado

Ações de escrita (quando vierem: ação específica, prévia, confirmação humana e idempotência),
limite de requisições por agente e o MCP 2026-07-28 nativo.
