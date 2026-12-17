package integrations

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/auth"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/apperr"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/audit"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/db"
)

// Service é a regra de aplicação dos tokens.
type Service struct {
	repo     *Repository
	authRepo *auth.Repository
	tx       *db.TxManager
	agora    func() time.Time
}

func NewService(repo *Repository, authRepo *auth.Repository, tx *db.TxManager) *Service {
	return &Service{repo: repo, authRepo: authRepo, tx: tx, agora: time.Now}
}

// exigirSessaoDoPainel recusa a gestão de tokens feita COM um token de API.
//
// Sem esta trava, um token vazado se perpetua: quem o tem emite um segundo
// token antes de o primeiro ser revogado, e a revogação não resolve nada.
// Emitir, mudar e revogar token é coisa de gente logada no painel.
func exigirSessaoDoPainel(ctx context.Context) (*auth.Usuario, error) {
	ator, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, apperr.Unauthorized
	}
	if auth.ViaTokenDeAPI(ctx) {
		return nil, apperr.Forbidden.WithMessage(
			"Tokens de API são geridos pelo painel, com login: um token não emite, altera nem revoga tokens.")
	}
	return ator, nil
}

func (s *Service) Listar(ctx context.Context, f FiltroDeTokens) ([]TokenDeAPI, int64, error) {
	ator, err := exigirSessaoDoPainel(ctx)
	if err != nil {
		return nil, 0, err
	}
	dados, total, err := s.repo.Listar(ctx, ator.PropertyID, f)
	if err != nil {
		return nil, 0, err
	}
	agora := s.agora()
	for i := range dados {
		dados[i].Status = statusDoToken(dados[i], agora)
	}
	return dados, total, nil
}

func (s *Service) Buscar(ctx context.Context, id uuid.UUID) (TokenDeAPI, error) {
	ator, err := exigirSessaoDoPainel(ctx)
	if err != nil {
		return TokenDeAPI{}, err
	}
	t, err := s.repo.Buscar(ctx, ator.PropertyID, id, false)
	if err != nil {
		return t, err
	}
	t.Status = statusDoToken(t, s.agora())
	return t, nil
}

// Criar emite o token. `urlDoMCP` é o endereço que vai na resposta.
func (s *Service) Criar(ctx context.Context, c CriarToken, urlDoMCP string) (TokenCriado, error) {
	ator, err := exigirSessaoDoPainel(ctx)
	if err != nil {
		return TokenCriado{}, err
	}
	nome, err := validarNome(c.Name)
	if err != nil {
		return TokenCriado{}, err
	}
	if err := validarValidade(c.ExpiresAt, s.agora()); err != nil {
		return TokenCriado{}, err
	}

	dono := ator.ID
	if c.UserID != nil && *c.UserID != ator.ID {
		if err := s.autorizarTokenDeOutro(ctx, ator, *c.UserID); err != nil {
			return TokenCriado{}, err
		}
		dono = *c.UserID
	}

	gerado, err := auth.GerarTokenDeAPI()
	if err != nil {
		return TokenCriado{}, err
	}

	var criado TokenDeAPI
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		id, err := s.repo.Inserir(ctx, NovoToken{
			PropriedadeID:  ator.PropertyID,
			UsuarioID:      dono,
			Nome:           nome,
			Prefixo:        gerado.Prefixo,
			Hash:           gerado.Hash,
			SomenteLeitura: c.ReadOnly,
			ExpiraEm:       c.ExpiresAt,
			CriadoPor:      ator.ID,
		})
		if err != nil {
			return err
		}
		criado, err = s.repo.Buscar(ctx, ator.PropertyID, id, false)
		if err != nil {
			return err
		}
		return audit.Criacao(ctx, s.repo.pool, entidadeToken, audit.VerboCriado, id, criado)
	})
	if err != nil {
		return TokenCriado{}, err
	}
	criado.Status = statusDoToken(criado, s.agora())

	return TokenCriado{
		TokenDeAPI: criado,
		Token:      gerado.Texto,
		MCP: InstrucoesMCP{
			URL:           urlDoMCP,
			ClaudeCommand: ComandoClaudeCode(urlDoMCP, gerado.Texto),
		},
	}, nil
}

// ComandoClaudeCode é a linha que liga o Claude Code ao gestor.
func ComandoClaudeCode(url, token string) string {
	return fmt.Sprintf(`claude mcp add --transport http whv-gestor %s --header "Authorization: Bearer %s"`, url, token)
}

// autorizarTokenDeOutro é a trava de escalada: emitir token para OUTRO usuário
// é, na prática, ganhar a identidade dele. Só pode quem já tem tudo o que esse
// usuário tem — a mesma régua de "não conceder mais do que possui" que o
// cadastro de usuários usa (modules/users/autoridade.go).
func (s *Service) autorizarTokenDeOutro(ctx context.Context, ator *auth.Usuario, alvoID uuid.UUID) error {
	alvo, err := s.authRepo.CarregarSessao(ctx, alvoID)
	if err != nil || alvo.PropertyID != ator.PropertyID {
		// Inexistente, inativo ou de outra propriedade: mesmo 422, sem dizer qual.
		return apperr.Validation(map[string]string{"user_id": "usuário inexistente ou inativo"})
	}
	if ator.RoleIsSystem {
		return nil
	}
	if alvo.RoleIsSystem {
		return apperr.Forbidden.WithMessage("Só um administrador emite token para um administrador.").
			WithDetails(map[string]any{"field": "user_id"})
	}

	var faltando []string
	for _, p := range alvo.Permissoes.Lista() {
		escopo, tem := ator.Permissoes.Escopo(p.Resource, p.Action)
		if !tem || (escopo == auth.EscopoOwn && p.Scope != auth.EscopoOwn) {
			faltando = append(faltando, p.Resource+":"+p.Action+":"+p.Scope)
		}
	}
	if len(faltando) > 0 {
		sort.Strings(faltando)
		if len(faltando) > 10 {
			faltando = append(faltando[:10], fmt.Sprintf("… e mais %d", len(faltando)-10))
		}
		return apperr.Forbidden.
			WithMessage("Você não pode emitir token para quem tem acesso que você não tem (falta a você: " +
				strings.Join(faltando, ", ") + ").").
			WithDetails(map[string]any{"field": "user_id", "missing": faltando})
	}
	return nil
}

// Atualizar é o PATCH (ausente não muda) e, com `put`, o PUT (validade
// ausente limpa).
func (s *Service) Atualizar(ctx context.Context, id uuid.UUID, a AtualizarToken, put bool) (TokenDeAPI, error) {
	ator, err := exigirSessaoDoPainel(ctx)
	if err != nil {
		return TokenDeAPI{}, err
	}

	var depois TokenDeAPI
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		antes, err := s.repo.Buscar(ctx, ator.PropertyID, id, true)
		if err != nil {
			return err
		}
		if antes.RevokedAt != nil {
			return apperr.InvalidStateTransition.WithMessage("Token revogado não volta: emita outro.")
		}

		nome := antes.Name
		if a.Name.Set {
			if nome, err = validarNome(a.Name.Value); err != nil {
				return err
			}
		}
		somenteLeitura := a.ReadOnly.Ou(antes.ReadOnly)
		expira := antes.ExpiresAt
		switch {
		case a.ExpiresAt.Set && a.ExpiresAt.Valid:
			v := a.ExpiresAt.Value
			if err := validarValidade(&v, s.agora()); err != nil {
				return err
			}
			expira = &v
		case a.ExpiresAt.DeveLimpar(), put && !a.ExpiresAt.Set:
			expira = nil
		}

		if err := s.repo.Alterar(ctx, id, nome, somenteLeitura, expira); err != nil {
			return err
		}
		if depois, err = s.repo.Buscar(ctx, ator.PropertyID, id, false); err != nil {
			return err
		}
		return audit.Alteracao(ctx, s.repo.pool, entidadeToken, audit.VerboAlterado, id, antes, depois)
	})
	if err != nil {
		return TokenDeAPI{}, err
	}
	depois.Status = statusDoToken(depois, s.agora())
	return depois, nil
}

// Revogar é o DELETE.
func (s *Service) Revogar(ctx context.Context, id uuid.UUID) error {
	ator, err := exigirSessaoDoPainel(ctx)
	if err != nil {
		return err
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		antes, err := s.repo.Buscar(ctx, ator.PropertyID, id, true)
		if err != nil {
			return err
		}
		if antes.RevokedAt != nil {
			return nil
		}
		if err := s.repo.Revogar(ctx, id); err != nil {
			return err
		}
		return audit.Exclusao(ctx, s.repo.pool, entidadeToken, "revogado", id, antes)
	})
}
