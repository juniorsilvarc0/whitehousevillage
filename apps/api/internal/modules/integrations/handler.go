package integrations

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/auth"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/apperr"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/db"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/httpx"
)

// CaminhoDoMCP é onde o servidor MCP escuta, já com o prefixo da API. Vive
// aqui (e não no router) porque a resposta do POST de token o devolve.
const CaminhoDoMCP = "/api/v1/mcp"

// Handler das rotas /integrations/api-tokens. Regra nenhuma aqui.
type Handler struct {
	svc *Service
	// urlPublica é o PUBLIC_URL da configuração; vazio, a URL do MCP é
	// deduzida do pedido.
	urlPublica string
}

// NovoHandler segue o construtor dos módulos (`pool, tx`) e recebe o endereço
// público do gestor, que vai na resposta da emissão do token.
func NovoHandler(pool *pgxpool.Pool, tx *db.TxManager, urlPublica string) *Handler {
	return &Handler{svc: NewService(NewRepository(pool), auth.NewRepository(pool), tx), urlPublica: urlPublica}
}

// ListarTokens — GET /integrations/api-tokens
func (h *Handler) ListarTokens(w http.ResponseWriter, r *http.Request) {
	pagina, porPagina := httpx.ParsePage(r)
	f := FiltroDeTokens{Status: httpx.Query(r, "status"), Pagina: pagina, PorPagina: porPagina}
	switch f.Status {
	case "", StatusAtivo, StatusVencido, StatusRevogado:
	default:
		httpx.Error(w, r, apperr.Validation(map[string]string{"status": "active, expired ou revoked"}))
		return
	}
	if bruto := httpx.Query(r, "user_id"); bruto != "" {
		id, err := uuid.Parse(bruto)
		if err != nil {
			httpx.Error(w, r, apperr.Validation(map[string]string{"user_id": "uuid inválido"}))
			return
		}
		f.UserID = &id
	}

	dados, total, err := h.svc.Listar(r.Context(), f)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, dados, httpx.Meta{Page: pagina, PerPage: porPagina, Total: total})
}

// CriarToken — POST /integrations/api-tokens
func (h *Handler) CriarToken(w http.ResponseWriter, r *http.Request) {
	corpo, err := httpx.Decode[CriarToken](r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	criado, err := h.svc.Criar(r.Context(), corpo, URLDoMCP(r, h.urlPublica))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	// O texto puro não pode ficar em cache de proxy nem do navegador.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", "/api/v1/integrations/api-tokens/"+criado.ID.String())
	httpx.JSON(w, http.StatusCreated, criado)
}

// BuscarToken — GET /integrations/api-tokens/{id}
func (h *Handler) BuscarToken(w http.ResponseWriter, r *http.Request) {
	id, err := idDaRota(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	t, err := h.svc.Buscar(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, t)
}

// SubstituirToken — PUT /integrations/api-tokens/{id}
func (h *Handler) SubstituirToken(w http.ResponseWriter, r *http.Request) {
	h.alterar(w, r, true)
}

// AtualizarToken — PATCH /integrations/api-tokens/{id}
func (h *Handler) AtualizarToken(w http.ResponseWriter, r *http.Request) {
	h.alterar(w, r, false)
}

func (h *Handler) alterar(w http.ResponseWriter, r *http.Request, put bool) {
	corpo, err := httpx.Decode[AtualizarToken](r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if put {
		if faltando := corpo.ObrigatoriosDoPut(); len(faltando) > 0 {
			httpx.Error(w, r, apperr.Validation(faltando))
			return
		}
	}
	id, err := idDaRota(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	t, err := h.svc.Atualizar(r.Context(), id, corpo, put)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, t)
}

// RevogarToken — DELETE /integrations/api-tokens/{id}
func (h *Handler) RevogarToken(w http.ResponseWriter, r *http.Request) {
	id, err := idDaRota(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Revogar(r.Context(), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func idDaRota(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperr.NotFound("Token")
	}
	return id, nil
}

// URLDoMCP monta o endereço público do servidor MCP. Com PUBLIC_URL
// configurado, é ele — em produção o painel fala com a API pela rede interna,
// e o pedido não carrega o host público. Sem ele (dev), deduz do pedido. É só
// o texto exibido na tela: nenhuma decisão de segurança depende dele.
func URLDoMCP(r *http.Request, urlPublica string) string {
	if urlPublica != "" {
		return urlPublica + CaminhoDoMCP
	}
	esquema := "http"
	if r.TLS != nil {
		esquema = "https"
	}
	if p := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])); p == "https" || p == "http" {
		esquema = p
	}
	host := r.Host
	if fh := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); fh != "" {
		host = fh
	}
	return esquema + "://" + host + CaminhoDoMCP
}
