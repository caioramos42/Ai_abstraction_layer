// Package ixc adapta o webservice do IXC à interface domain.Repository. Somente leitura.
package ixc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/caioramos42/ORM_IXC_GOLang/model/searchUtils"
)

const maxResponse = 4 << 20

type Repository struct {
	base, auth string
	http       *http.Client
}

// New exige HTTPS, pois o token segue em autenticação Basic.
// HTTP só é aceito para localhost ou com allowHTTP.
func New(host, token string, allowHTTP bool) (*Repository, error) {
	host = strings.TrimRight(strings.TrimSpace(host), "/")
	if !strings.Contains(host, "://") {
		host = "https://" + host
	}
	u, err := url.Parse(host)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("IXC_HOST inválido")
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme == "http" && !local && !allowHTTP {
		return nil, errors.New("IXC_HOST sem HTTPS; defina IXC_ALLOW_INSECURE_HTTP=true se for intencional")
	}
	if !strings.HasSuffix(host, "/webservice/v1") {
		host += "/webservice/v1"
	}
	return &Repository{
		base: host,
		auth: "Basic " + base64.StdEncoding.EncodeToString([]byte(token)),
		http: &http.Client{
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// list faz a consulta respeitando o cancelamento do context.
// Os erros nunca incluem o corpo da resposta, que pode ter dados de clientes.
func (r *Repository) list(ctx context.Context, search *searchUtils.SearchModel) ([]record, int, error) {
	body, err := search.ToJson()
	if err != nil {
		return nil, 0, fmt.Errorf("montar busca: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.base+"/"+url.PathEscape(search.GetTable()), bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", r.auth)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("ixcsoft", "listar")

	res, err := r.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("IXC %s: %w", search.GetTable(), err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("IXC %s: HTTP %d", search.GetTable(), res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return nil, 0, fmt.Errorf("IXC %s: leitura: %w", search.GetTable(), err)
	}
	if len(raw) > maxResponse {
		return nil, 0, fmt.Errorf("IXC %s: resposta grande demais", search.GetTable())
	}
	var out struct {
		Type    string          `json:"type"`
		Total   json.RawMessage `json:"total"`
		Records []record        `json:"registros"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, 0, fmt.Errorf("IXC %s: resposta não é o JSON esperado", search.GetTable())
	}
	// O IXC pode responder HTTP 200 com {"type":"error"}.
	if out.Type == "error" || (out.Total == nil && out.Records == nil) {
		return nil, 0, fmt.Errorf("IXC %s: o webservice recusou a consulta", search.GetTable())
	}
	total, err := strconv.Atoi(strings.Trim(string(out.Total), `"`))
	if err != nil {
		total = len(out.Records)
	}
	return out.Records, total, nil
}
