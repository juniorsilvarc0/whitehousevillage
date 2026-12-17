package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/apperr"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/httpx"
)

// Autenticador resolve a identidade da requisição a partir do Bearer token.
type Autenticador struct {
	jwt  *Emissor
	repo *Repository
}

func NewAutenticador(emissor *Emissor, repo *Repository) *Autenticador {
	return &Autenticador{jwt: emissor, repo: repo}
}

// Middleware exige um access token válido e carrega usuário + permissões do
// BANCO a cada requisição.
//
// As permissões vêm do banco, e não do JWT, de propósito: o contrato promete
// que alterar a matriz de um perfil "vale na requisição seguinte, sem deploy e
// sem novo login". Com a matriz assada no token, ela só valeria daqui a 15 min
// — e revogar acesso de alguém demoraria o mesmo tanto. O custo é uma consulta
// indexada por requisição.
func (a *Autenticador) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bruto := tokenDoHeader(r)
		if bruto == "" {
			httpx.Error(w, r, apperr.Unauthorized)
			return
		}

		if EhTokenDeAPI(bruto) {
			a.autenticarTokenDeAPI(w, r, next, bruto)
			return
		}

		claims, err := a.jwt.Parse(bruto)
		if err != nil {
			if errors.Is(err, ErrTokenExpirado) {
				// details distingue "expirou" de "inválido" para o painel saber
				// que vale a pena chamar /auth/refresh antes de mandar relogar.
				httpx.Error(w, r, apperr.Unauthorized.WithDetails(map[string]string{"reason": "expired"}))
				return
			}
			httpx.Error(w, r, apperr.Unauthorized.WithCause(err))
			return
		}

		usuarioID, err := claims.UsuarioID()
		if err != nil {
			httpx.Error(w, r, apperr.Unauthorized.WithCause(err))
			return
		}

		usuario, err := a.repo.CarregarSessao(r.Context(), usuarioID)
		if err != nil {
			httpx.Error(w, r, err)
			return
		}

		ctx := WithUser(r.Context(), usuario)
		ctx = httpx.ComAtor(ctx, usuario.ID.String())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// autenticarTokenDeAPI é o ramo do token `whv_`. A identidade montada é a do
// usuário dono, pelo MESMO CarregarSessao do login: perfil, matriz e o filtro
// de conta ativa vêm do banco a cada requisição, e um token nunca vê mais do
// que o usuário dele veria no painel.
func (a *Autenticador) autenticarTokenDeAPI(w http.ResponseWriter, r *http.Request, next http.Handler, bruto string) {
	token, err := a.repo.ResolverTokenDeAPI(r.Context(), HashDoTokenDeAPI(bruto))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}

	usuario, err := a.repo.CarregarSessao(r.Context(), token.UsuarioID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	usuario.TokenDeAPI = token.ID
	if token.SomenteLeitura {
		usuario.SomenteLeitura = true
		RecortarSomenteLeitura(usuario)
	}

	// Carimbo de uso fora do caminho crítico de erro: falhar em gravar
	// `last_used_at` não pode negar uma requisição legítima.
	if err := a.repo.CarimbarUsoDoToken(r.Context(), token.ID); err != nil {
		slog.WarnContext(r.Context(), "não consegui carimbar o uso do token de API", "token_id", token.ID, "err", err)
	}

	ctx := WithUser(r.Context(), usuario)
	ctx = httpx.ComAtor(ctx, usuario.ID.String())
	next.ServeHTTP(w, r.WithContext(ctx))
}

func tokenDoHeader(r *http.Request) string {
	cabecalho := r.Header.Get("Authorization")
	if cabecalho == "" {
		return ""
	}
	// O esquema é case-insensitive pela RFC 7235; "bearer" minúsculo é comum em
	// cliente escrito à mão e recusá-lo só gera suporte.
	partes := strings.SplitN(cabecalho, " ", 2)
	if len(partes) != 2 || !strings.EqualFold(partes[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(partes[1])
}
