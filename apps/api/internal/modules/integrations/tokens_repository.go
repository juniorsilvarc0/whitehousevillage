package integrations

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/apperr"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/db"
)

// Repository é o SQL de api_tokens. Toda consulta filtra por propriedade.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) exec(ctx context.Context) db.DBTX { return db.From(ctx, r.pool) }

const camposToken = `
	t.id, t.name, t.prefix, t.user_id, u.name, t.read_only, t.expires_at,
	t.last_used_at, t.revoked_at, t.created_by, t.created_at`

func scanToken(row pgx.Row) (TokenDeAPI, error) {
	var t TokenDeAPI
	err := row.Scan(&t.ID, &t.Name, &t.Prefix, &t.UserID, &t.UserName, &t.ReadOnly, &t.ExpiresAt,
		&t.LastUsedAt, &t.RevokedAt, &t.CreatedBy, &t.CreatedAt)
	return t, err
}

// NovoToken é a linha a inserir.
type NovoToken struct {
	PropriedadeID  uuid.UUID
	UsuarioID      uuid.UUID
	Nome           string
	Prefixo        string
	Hash           []byte
	SomenteLeitura bool
	ExpiraEm       *time.Time
	CriadoPor      uuid.UUID
}

func (r *Repository) Inserir(ctx context.Context, n NovoToken) (uuid.UUID, error) {
	const q = `
		INSERT INTO api_tokens (property_id, user_id, name, prefix, token_hash, read_only, expires_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`
	var id uuid.UUID
	err := r.exec(ctx).QueryRow(ctx, q, n.PropriedadeID, n.UsuarioID, n.Nome, n.Prefixo, n.Hash,
		n.SomenteLeitura, n.ExpiraEm, n.CriadoPor).Scan(&id)
	if err != nil {
		return uuid.Nil, db.MapError(err)
	}
	return id, nil
}

// Buscar devolve o token da propriedade. `paraAlterar` trava a linha.
func (r *Repository) Buscar(ctx context.Context, propriedade, id uuid.UUID, paraAlterar bool) (TokenDeAPI, error) {
	q := `SELECT ` + camposToken + `
		  FROM api_tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.id = $1 AND t.property_id = $2`
	if paraAlterar {
		q += ` FOR UPDATE OF t`
	}
	t, err := scanToken(r.exec(ctx).QueryRow(ctx, q, id, propriedade))
	if errors.Is(err, pgx.ErrNoRows) {
		return t, apperr.NotFound("Token")
	}
	if err != nil {
		return t, db.MapError(err)
	}
	return t, nil
}

func (r *Repository) Listar(ctx context.Context, propriedade uuid.UUID, f FiltroDeTokens) ([]TokenDeAPI, int64, error) {
	where := ` WHERE t.property_id = $1`
	args := []any{propriedade}
	switch f.Status {
	case StatusAtivo:
		where += ` AND t.revoked_at IS NULL AND (t.expires_at IS NULL OR t.expires_at > now())`
	case StatusVencido:
		where += ` AND t.revoked_at IS NULL AND t.expires_at <= now()`
	case StatusRevogado:
		where += ` AND t.revoked_at IS NOT NULL`
	}
	if f.UserID != nil {
		args = append(args, *f.UserID)
		where += ` AND t.user_id = $2`
	}

	var total int64
	if err := r.exec(ctx).QueryRow(ctx, `SELECT count(*) FROM api_tokens t`+where, args...).Scan(&total); err != nil {
		return nil, 0, db.MapError(err)
	}

	args = append(args, f.PorPagina, (f.Pagina-1)*f.PorPagina)
	q := `SELECT ` + camposToken + ` FROM api_tokens t JOIN users u ON u.id = t.user_id` + where +
		` ORDER BY t.created_at DESC, t.id LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args))
	rows, err := r.exec(ctx).Query(ctx, q, args...)
	if err != nil {
		return nil, 0, db.MapError(err)
	}
	defer rows.Close()

	out := []TokenDeAPI{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, 0, db.MapError(err)
		}
		out = append(out, t)
	}
	return out, total, db.MapError(rows.Err())
}

// Alterar grava nome, só leitura e validade (o PUT/PATCH já resolvidos).
func (r *Repository) Alterar(ctx context.Context, id uuid.UUID, nome string, somenteLeitura bool, expira *time.Time) error {
	const q = `
		UPDATE api_tokens
		   SET name = $2, read_only = $3, expires_at = $4, updated_at = now()
		 WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id, nome, somenteLeitura, expira)
	return db.MapError(err)
}

// Revogar é a exclusão soft. Idempotente: revogar de novo mantém a data da
// primeira revogação.
func (r *Repository) Revogar(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE api_tokens SET revoked_at = COALESCE(revoked_at, now()), updated_at = now() WHERE id = $1`
	_, err := r.exec(ctx).Exec(ctx, q, id)
	return db.MapError(err)
}
