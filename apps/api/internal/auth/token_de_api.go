package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/apperr"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/db"
)

// Tokens de API (docs/spec.md §14): `whv_` + 32 bytes aleatórios em base64url.
//
// O token AGE COMO UM USUÁRIO. Não tem matriz própria — a permissão é a do
// perfil do usuário dono, relida do banco a cada requisição, exatamente como
// no login. O único recorte possível é "só leitura" (ver RecortarSomenteLeitura).
// Desativar o usuário derruba os tokens dele na requisição seguinte, porque
// CarregarSessao filtra `active` e `deleted_at`.

// PrefixoDeTokenDeAPI distingue o token de API do JWT no mesmo cabeçalho
// `Authorization: Bearer`. JWT nunca começa assim (começa com `eyJ`).
const PrefixoDeTokenDeAPI = "whv_"

// tamanhoDoPrefixoExibido é quanto do texto puro fica gravado para a tela
// identificar o token ("whv_a1B2c3D4…") sem guardar nada que autentique.
const tamanhoDoPrefixoExibido = len(PrefixoDeTokenDeAPI) + 8

// TokenGerado é o resultado da emissão: o texto puro vai para a resposta UMA
// vez; prefixo e hash vão para o banco.
type TokenGerado struct {
	Texto   string
	Prefixo string
	Hash    []byte
}

// GerarTokenDeAPI sorteia um token novo.
func GerarTokenDeAPI() (TokenGerado, error) {
	bruto := make([]byte, 32)
	if _, err := rand.Read(bruto); err != nil {
		return TokenGerado{}, apperr.Internal.WithCause(err)
	}
	texto := PrefixoDeTokenDeAPI + base64.RawURLEncoding.EncodeToString(bruto)
	return TokenGerado{Texto: texto, Prefixo: texto[:tamanhoDoPrefixoExibido], Hash: HashDoTokenDeAPI(texto)}, nil
}

// HashDoTokenDeAPI é o sha256 do texto puro. Sem sal de propósito: o token já
// tem 256 bits de entropia, e o hash precisa ser determinístico para virar
// chave de busca (UNIQUE em api_tokens.token_hash).
func HashDoTokenDeAPI(texto string) []byte {
	soma := sha256.Sum256([]byte(texto))
	return soma[:]
}

// EhTokenDeAPI diz se o portador do cabeçalho é um token de API.
func EhTokenDeAPI(bruto string) bool { return strings.HasPrefix(bruto, PrefixoDeTokenDeAPI) }

// TokenResolvido é o que a autenticação precisa saber do token.
type TokenResolvido struct {
	ID             uuid.UUID
	UsuarioID      uuid.UUID
	SomenteLeitura bool
}

// ResolverTokenDeAPI acha o token ATIVO (não revogado, não vencido) pelo hash.
// Token desconhecido, revogado ou vencido devolve o MESMO 401: diferenciar
// diria a quem testa tokens roubados qual deles já existiu.
func (r *Repository) ResolverTokenDeAPI(ctx context.Context, hash []byte) (TokenResolvido, error) {
	const q = `
		SELECT t.id, t.user_id, t.read_only
		  FROM api_tokens t
		  JOIN users u ON u.id = t.user_id AND u.property_id = t.property_id
		 WHERE t.token_hash = $1
		   AND t.revoked_at IS NULL
		   AND (t.expires_at IS NULL OR t.expires_at > now())`

	var t TokenResolvido
	err := r.exec(ctx).QueryRow(ctx, q, hash).Scan(&t.ID, &t.UsuarioID, &t.SomenteLeitura)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, apperr.Unauthorized
	}
	if err != nil {
		return t, db.MapError(err)
	}
	return t, nil
}

// CarimbarUsoDoToken grava `last_used_at`, no máximo uma vez por minuto por
// token: um agente faz dezenas de chamadas em sequência, e um UPDATE por
// requisição seria escrita sem informação nova.
func (r *Repository) CarimbarUsoDoToken(ctx context.Context, id uuid.UUID) error {
	const q = `
		UPDATE api_tokens SET last_used_at = now()
		 WHERE id = $1
		   AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`
	_, err := r.exec(ctx).Exec(ctx, q, id)
	return err
}

// RecortarSomenteLeitura reduz a matriz às células `ver`. Usado pelo token
// marcado como só leitura: o middleware de rota passa a negar qualquer
// criar/editar/excluir com o mesmo 403 de quem não tem a célula.
//
// Tira também o sinalizador de perfil raiz: as travas de escalada tratam a
// raiz como "tudo", e um token só leitura de um administrador não pode herdar
// esse "tudo" em nenhum caminho de escrita.
func RecortarSomenteLeitura(u *Usuario) {
	recortado := make(Conjunto, len(u.Permissoes))
	for k, escopo := range u.Permissoes {
		if _, acao, ok := desmembrar(k); ok && acao == AcaoVer {
			recortado[k] = escopo
		}
	}
	u.Permissoes = recortado
	u.RoleIsSystem = false
}

// ViaTokenDeAPI diz se a requisição foi autenticada por token de API, e não
// por sessão do painel. A gestão de tokens recusa essa origem: um token
// vazado não pode emitir outro token para continuar vivo depois de revogado.
func ViaTokenDeAPI(ctx context.Context) bool {
	u, ok := UserFrom(ctx)
	return ok && u.TokenDeAPI != uuid.Nil
}
