package router

import (
	"net/http"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/auth"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/modules/integrations"
	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/modules/integrations/mcp"
)

// RotaDoMCP é a porta do servidor MCP, relativa ao prefixo da API.
const RotaDoMCP = "/mcp"

// rotasIntegracoes declara os tokens de API e o servidor MCP (tag
// `Integrações` da OpenAPI; docs/integracao.md §6).
//
// Os tokens são um CRUD comum do recurso `integrations`, com uma trava que
// não cabe na tabela e mora no service: pedido autenticado POR token de API é
// recusado nas seis rotas (um token não emite, altera nem revoga token).
//
// O `/mcp` é AcessoAutenticado, sem célula da matriz, porque ele é só uma
// porta: cada ferramenta que faz alguma coisa reexecuta a rota de destino
// pela tabela inteira, com o mesmo token, e a célula que vale é a DELA
// (internal/modules/integrations/mcp/despacho.go). Exigir uma célula aqui
// seria uma segunda chave para a mesma porta, sem proteger nada a mais.
func rotasIntegracoes(d Deps) []Rota {
	const rec = integrations.Recurso // "integrations"

	return []Rota{
		{Metodo: http.MethodGet, Path: "/integrations/api-tokens", Acesso: AcessoPermissao, Recurso: rec, Acao: auth.AcaoVer, Handler: d.Integracoes.ListarTokens},
		{Metodo: http.MethodPost, Path: "/integrations/api-tokens", Acesso: AcessoPermissao, Recurso: rec, Acao: auth.AcaoCriar, Handler: d.Integracoes.CriarToken},
		{Metodo: http.MethodGet, Path: "/integrations/api-tokens/{id}", Acesso: AcessoPermissao, Recurso: rec, Acao: auth.AcaoVer, Handler: d.Integracoes.BuscarToken},
		{Metodo: http.MethodPut, Path: "/integrations/api-tokens/{id}", Acesso: AcessoPermissao, Recurso: rec, Acao: auth.AcaoEditar, Handler: d.Integracoes.SubstituirToken},
		{Metodo: http.MethodPatch, Path: "/integrations/api-tokens/{id}", Acesso: AcessoPermissao, Recurso: rec, Acao: auth.AcaoEditar, Handler: d.Integracoes.AtualizarToken},
		{Metodo: http.MethodDelete, Path: "/integrations/api-tokens/{id}", Acesso: AcessoPermissao, Recurso: rec, Acao: auth.AcaoExcluir, Handler: d.Integracoes.RevogarToken},

		{
			Metodo: http.MethodPost, Path: RotaDoMCP, Acesso: AcessoAutenticado,
			Motivo: "porta do servidor MCP: cada ferramenta reexecuta a rota de destino pela tabela, com o mesmo token, " +
				"e a célula da matriz que vale é a da rota de destino",
			Handler: d.MCP.ServeHTTP,
		},
	}
}

// rotasParaOMCP converte a tabela no formato que o catálogo do MCP consome.
func rotasParaOMCP(tabela []Rota) []mcp.Rota {
	out := make([]mcp.Rota, 0, len(tabela))
	for _, r := range tabela {
		out = append(out, mcp.Rota{
			Metodo: r.Metodo, Path: r.Path, Publica: r.Acesso == AcessoPublico, NaRaiz: r.NaRaiz,
			Recurso: r.Recurso, Acao: r.Acao,
		})
	}
	return out
}
