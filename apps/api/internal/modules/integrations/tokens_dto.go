// Package integrations implementa o que atravessa a fronteira do sistema para
// fora do painel (docs/integracao.md): por ora, os tokens de API e o servidor
// MCP que os usa (subpacote mcp).
//
// # Token de API em uma frase
//
// Um token `whv_…` é a senha de um USUÁRIO para máquinas: quem o apresenta é
// esse usuário, com a matriz do perfil dele, relida do banco a cada pedido. A
// tela de tokens só decide QUAL usuário, se é só leitura e até quando vale.
package integrations

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/apperr"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/httpx"
)

// Recurso é a linha do catálogo de RBAC ("Integrações e tokens",
// cmd/seed/acesso.go). Sem escopo `own`: token é configuração da casa.
const Recurso = "integrations"

// entidadeToken é o `entity` da trilha de auditoria.
const entidadeToken = "api_tokens"

// tamanhoMaximoDoNome espelha o CHECK da coluna.
const tamanhoMaximoDoNome = 80

// TokenDeAPI é o token como a API o devolve — nunca com o texto puro.
type TokenDeAPI struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	UserID     uuid.UUID  `json:"user_id"`
	UserName   string     `json:"user_name"`
	ReadOnly   bool       `json:"read_only"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	CreatedBy  uuid.UUID  `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	// Status resume as três colunas de vida: active | expired | revoked.
	Status string `json:"status"`
}

// Status possíveis do token.
const (
	StatusAtivo    = "active"
	StatusVencido  = "expired"
	StatusRevogado = "revoked"
)

func statusDoToken(t TokenDeAPI, agora time.Time) string {
	switch {
	case t.RevokedAt != nil:
		return StatusRevogado
	case t.ExpiresAt != nil && !t.ExpiresAt.After(agora):
		return StatusVencido
	default:
		return StatusAtivo
	}
}

// TokenCriado é a resposta do POST: a ÚNICA vez em que o texto puro sai.
type TokenCriado struct {
	TokenDeAPI
	// Token é o texto puro. Não é gravado em lugar nenhum; perdeu, revoga e
	// emite outro.
	Token string `json:"token"`
	// MCP traz o endereço do servidor MCP e o comando pronto para o Claude
	// Code, para quem emite o token não precisar montar nada à mão.
	MCP InstrucoesMCP `json:"mcp"`
}

// InstrucoesMCP é o "como usar" que acompanha o token recém-criado.
type InstrucoesMCP struct {
	URL           string `json:"url"`
	ClaudeCommand string `json:"claude_command"`
}

// CriarToken é o corpo do POST.
type CriarToken struct {
	Name string `json:"name" validate:"required"`
	// UserID é o usuário como quem o token age. Ausente: quem está criando.
	UserID    *uuid.UUID `json:"user_id"`
	ReadOnly  bool       `json:"read_only"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// AtualizarToken é o corpo do PATCH e do PUT. O usuário do token não muda
// depois de emitido: trocar de dono é emitir outro, para a trilha nunca ter um
// token que agiu como duas pessoas.
type AtualizarToken struct {
	Name      httpx.Opt[string]    `json:"name"`
	ReadOnly  httpx.Opt[bool]      `json:"read_only"`
	ExpiresAt httpx.Opt[time.Time] `json:"expires_at"`
}

// ObrigatoriosDoPut é o `required` do PUT, que no contrato vive no allOf.
func (a AtualizarToken) ObrigatoriosDoPut() map[string]string {
	faltando := map[string]string{}
	if !a.Name.Set {
		faltando["name"] = "obrigatório no PUT"
	}
	if !a.ReadOnly.Set {
		faltando["read_only"] = "obrigatório no PUT"
	}
	return faltando
}

// FiltroDeTokens é o que a listagem aceita.
type FiltroDeTokens struct {
	Status    string
	UserID    *uuid.UUID
	Pagina    int
	PorPagina int
}

func validarNome(nome string) (string, error) {
	nome = strings.TrimSpace(nome)
	if nome == "" || len([]rune(nome)) > tamanhoMaximoDoNome {
		return "", apperr.Validation(map[string]string{"name": "de 1 a 80 caracteres"})
	}
	return nome, nil
}

func validarValidade(expira *time.Time, agora time.Time) error {
	if expira != nil && !expira.After(agora) {
		return apperr.Validation(map[string]string{"expires_at": "precisa estar no futuro"})
	}
	return nil
}
