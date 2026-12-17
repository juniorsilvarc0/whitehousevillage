//go:build integration

// Tokens de API e servidor MCP pela porta da frente.
//
// Em linguagem de negócio: quem opera o gestor emite um token no painel, entrega
// ao Claude Code dele, e a partir daí o agente cadastra, edita e consulta pelo
// chat. Estes testes fixam as quatro promessas que tornam isso seguro:
//
//  1. o token age como o USUÁRIO dele — nem mais, nem menos — e a trilha de
//     auditoria diz quem foi;
//  2. "só leitura" é só leitura;
//  3. token vazado não se perpetua: não emite outro token, e revogar, vencer
//     ou desativar o usuário o derruba na requisição seguinte;
//  4. emitir token para outra pessoa exige ter tudo o que ela tem.
package router

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/auth"
)

// ─────────────────────────── Apoio ──────────────────────────────────────────

func (a *ambiente) garantirRecursosDoMCP(t *testing.T) {
	t.Helper()
	a.garantirRecursos(t)
	const q = `
		INSERT INTO resources (code, label, group_label, actions, supports_own, sort_order)
		VALUES ($1, $2, $3, $4::text[], false, $5)
		ON CONFLICT (code) DO NOTHING`
	for _, r := range []struct {
		codigo, rotulo string
		ordem          int32
	}{
		{"integrations", "Integrações e tokens", 63},
		{"contacts", "Contatos", 21},
	} {
		if _, err := a.pool.Exec(a.ctx, q, r.codigo, r.rotulo, "QA", auth.AcoesValidas, r.ordem); err != nil {
			t.Fatalf("catálogo de recursos (%s): %v", r.codigo, err)
		}
	}
}

func tudoDe(recursos ...string) []auth.Permissao {
	var out []auth.Permissao
	for _, r := range recursos {
		for _, acao := range auth.AcoesValidas {
			out = append(out, auth.Permissao{Resource: r, Action: acao, Scope: auth.EscopoAll})
		}
	}
	return out
}

// usuarioComTokens cria o usuário e, ANTES da limpeza dele, a dos tokens e
// contatos que o teste criar em nome dele (Cleanup é LIFO).
func (a *ambiente) usuarioComTokens(t *testing.T, apelido string, perms []auth.Permissao) usuarioDeTeste {
	t.Helper()
	u := a.criarUsuario(t, apelido, a.criarPerfil(t, apelido, perms))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = a.pool.Exec(ctx, `DELETE FROM audit_log WHERE entity = 'api_tokens' AND entity_id IN
			(SELECT id FROM api_tokens WHERE user_id = $1 OR created_by = $1)`, u.ID)
		if _, err := a.pool.Exec(ctx, `DELETE FROM api_tokens WHERE user_id = $1 OR created_by = $1`, u.ID); err != nil {
			t.Logf("LIMPEZA INCOMPLETA: tokens de %s ficaram no banco (%v)", u.ID, err)
		}
	})
	return u
}

type tokenEmitido struct {
	ID    uuid.UUID `json:"id"`
	Token string    `json:"token"`
	MCP   struct {
		URL           string `json:"url"`
		ClaudeCommand string `json:"claude_command"`
	} `json:"mcp"`
}

func (a *ambiente) emitirToken(t *testing.T, sessao string, corpo map[string]any) tokenEmitido {
	t.Helper()
	resp := a.chamar(t, http.MethodPost, "/integrations/api-tokens", sessao, corpo)
	if resp.Status != http.StatusCreated {
		t.Fatalf("emitindo token: status %d — %s", resp.Status, resp.Corpo)
	}
	var env struct {
		Data tokenEmitido `json:"data"`
	}
	resp.decodificar(t, &env)
	if !strings.HasPrefix(env.Data.Token, auth.PrefixoDeTokenDeAPI) {
		t.Fatalf("token emitido sem o prefixo whv_: %q", env.Data.Token)
	}
	return env.Data
}

// resultadoMCP é o tools/call como o cliente o recebe.
type resultadoMCP struct {
	Texto   string
	IsError bool
}

func (a *ambiente) chamarMCP(t *testing.T, token, metodo string, params any) resposta {
	t.Helper()
	corpo := map[string]any{"jsonrpc": "2.0", "id": 1, "method": metodo}
	if params != nil {
		corpo["params"] = params
	}
	return a.chamar(t, http.MethodPost, RotaDoMCP, token, corpo)
}

func (a *ambiente) ferramenta(t *testing.T, token, nome string, args map[string]any) resultadoMCP {
	t.Helper()
	resp := a.chamarMCP(t, token, "tools/call", map[string]any{"name": nome, "arguments": args})
	if resp.Status != http.StatusOK {
		t.Fatalf("tools/call %s: status %d — %s", nome, resp.Status, resp.Corpo)
	}
	var env struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	resp.decodificar(t, &env)
	if env.Error != nil {
		t.Fatalf("tools/call %s: erro de protocolo %q", nome, env.Error.Message)
	}
	if len(env.Result.Content) == 0 {
		t.Fatalf("tools/call %s sem conteúdo: %s", nome, resp.Corpo)
	}
	return resultadoMCP{Texto: env.Result.Content[0].Text, IsError: env.Result.IsError}
}

// idDoCorpo tira o "id" do JSON que vem depois da linha de status.
func idDoCorpo(t *testing.T, texto string) uuid.UUID {
	t.Helper()
	i := strings.Index(texto, "{")
	if i < 0 {
		t.Fatalf("resposta sem JSON: %s", texto)
	}
	var env struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(strings.NewReader(texto[i:])).Decode(&env); err != nil {
		t.Fatalf("decodificando %s: %v", texto, err)
	}
	return env.Data.ID
}

func (a *ambiente) apagarContato(t *testing.T, id uuid.UUID) {
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = a.pool.Exec(ctx, `DELETE FROM pii_access_log WHERE contact_id = $1`, id)
		_, _ = a.pool.Exec(ctx, `DELETE FROM audit_log WHERE entity_id = $1`, id)
		_, _ = a.pool.Exec(ctx, `DELETE FROM contacts WHERE id = $1`, id)
	})
}

// ─────────────────────────── 1. Age como o usuário ──────────────────────────

func TestTokenDeAPICadastraPeloMCPComoOUsuarioDono(t *testing.T) {
	a := subirAPI(t)
	a.garantirRecursosDoMCP(t)
	u := a.usuarioComTokens(t, "mcp_dono", tudoDe("integrations", "contacts"))
	tok := a.emitirToken(t, u.Token, map[string]any{"name": "Claude Code da recepção"})

	if !strings.HasSuffix(tok.MCP.URL, "/api/v1/mcp") || !strings.Contains(tok.MCP.ClaudeCommand, tok.Token) {
		t.Fatalf("instruções do MCP incompletas: %+v", tok.MCP)
	}

	// O aperto de mão do protocolo.
	ini := a.chamarMCP(t, tok.Token, "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "qa", "version": "1"},
	})
	if ini.Status != http.StatusOK || !strings.Contains(string(ini.Corpo), `"protocolVersion":"2025-06-18"`) {
		t.Fatalf("initialize: %d — %s", ini.Status, ini.Corpo)
	}
	notificacao := a.chamar(t, http.MethodPost, RotaDoMCP, tok.Token,
		map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	if notificacao.Status != http.StatusAccepted {
		t.Fatalf("notificação: %d, esperado 202 sem corpo", notificacao.Status)
	}

	// Cadastro de verdade, pela API inteira.
	criar := a.ferramenta(t, tok.Token, "executar_operacao", map[string]any{
		"metodo": "POST", "caminho": "/contacts",
		"corpo": map[string]any{"name": "Cliente Via MCP", "lgpd_basis": "contrato"},
	})
	if criar.IsError || !strings.HasPrefix(criar.Texto, "HTTP 201") {
		t.Fatalf("criar contato pelo MCP: %s", criar.Texto)
	}
	id := idDoCorpo(t, criar.Texto)
	a.apagarContato(t, id)

	// Edição e leitura com o caminho concreto.
	editar := a.ferramenta(t, tok.Token, "executar_operacao", map[string]any{
		"metodo": "PATCH", "caminho": "/contacts/" + id.String(), "corpo": map[string]any{"city": "Fortaleza"},
	})
	if editar.IsError || !strings.Contains(editar.Texto, `"city": "Fortaleza"`) {
		t.Fatalf("editar pelo MCP: %s", editar.Texto)
	}

	// A trilha diz QUEM: o usuário dono do token, e que veio pelo MCP.
	var ator uuid.UUID
	var agente string
	if err := a.pool.QueryRow(a.ctx, `
		SELECT actor_id, user_agent FROM audit_log
		 WHERE entity_id = $1 AND action = 'contacts.criado'`, id).Scan(&ator, &agente); err != nil {
		t.Fatalf("trilha da criação: %v", err)
	}
	if ator != u.ID || !strings.Contains(agente, "whv-mcp") {
		t.Fatalf("trilha: ator=%s (esperado %s), user_agent=%q", ator, u.ID, agente)
	}

	// Campo errado continua sendo 422 — a regra da casa vale pelo MCP.
	errado := a.ferramenta(t, tok.Token, "executar_operacao", map[string]any{
		"metodo": "PATCH", "caminho": "/contacts/" + id.String(), "corpo": map[string]any{"cidade": "Fortaleza"},
	})
	if !errado.IsError || !strings.Contains(errado.Texto, "VALIDATION_ERROR") {
		t.Fatalf("campo desconhecido pelo MCP não virou 422: %s", errado.Texto)
	}
}

// O agente não pode fazer pelo MCP o que o usuário não faz no painel: o
// catálogo marca, e a execução recebe o 403 da rota de destino.
func TestMCPNaoAmpliaAPermissaoDoUsuario(t *testing.T) {
	a := subirAPI(t)
	a.garantirRecursosDoMCP(t)
	perms := append(tudoDe("integrations"), auth.Permissao{Resource: "contacts", Action: auth.AcaoVer, Scope: auth.EscopoAll})
	u := a.usuarioComTokens(t, "mcp_limitado", perms)
	tok := a.emitirToken(t, u.Token, map[string]any{"name": "limitado"})

	lista := a.ferramenta(t, tok.Token, "listar_operacoes", map[string]any{"busca": "/contacts"})
	if !strings.Contains(lista.Texto, "POST   /contacts — ") || !strings.Contains(lista.Texto, "[contacts:criar — você NÃO tem]") {
		t.Fatalf("catálogo não marcou a falta de permissão:\n%s", lista.Texto)
	}

	r := a.ferramenta(t, tok.Token, "executar_operacao", map[string]any{
		"metodo": "POST", "caminho": "/contacts", "corpo": map[string]any{"name": "Nao Pode"},
	})
	if !r.IsError || !strings.HasPrefix(r.Texto, "HTTP 403") {
		t.Fatalf("criar sem permissão pelo MCP: %s", r.Texto)
	}
}

// ─────────────────────────── 2. Só leitura ──────────────────────────────────

func TestTokenSoLeituraLeMasNaoGrava(t *testing.T) {
	a := subirAPI(t)
	a.garantirRecursosDoMCP(t)
	u := a.usuarioComTokens(t, "mcp_leitura", tudoDe("integrations", "contacts"))
	tok := a.emitirToken(t, u.Token, map[string]any{"name": "leitura", "read_only": true})

	if r := a.chamar(t, http.MethodGet, "/contacts?per_page=1", tok.Token, nil); r.Status != http.StatusOK {
		t.Fatalf("leitura com token só leitura: %d — %s", r.Status, r.Corpo)
	}
	r := a.chamar(t, http.MethodPost, "/contacts", tok.Token, map[string]any{"name": "Nao Grava"})
	if r.Status != http.StatusForbidden || r.codigoDeErro(t) != "FORBIDDEN" {
		t.Fatalf("escrita com token só leitura: %d — %s", r.Status, r.Corpo)
	}

	eu := a.ferramenta(t, tok.Token, "quem_sou_eu", map[string]any{})
	if !strings.Contains(eu.Texto, "SÓ LEITURA") || strings.Contains(eu.Texto, "criar(") {
		t.Fatalf("quem_sou_eu de token só leitura:\n%s", eu.Texto)
	}
}

// ─────────────────────────── 3. Token vazado não se perpetua ────────────────

func TestTokenNaoEmiteNemRevogaToken(t *testing.T) {
	a := subirAPI(t)
	a.garantirRecursosDoMCP(t)
	u := a.usuarioComTokens(t, "mcp_perpetuo", tudoDe("integrations"))
	tok := a.emitirToken(t, u.Token, map[string]any{"name": "vazado"})

	for _, c := range []struct {
		metodo, caminho string
		corpo           any
	}{
		{http.MethodGet, "/integrations/api-tokens", nil},
		{http.MethodPost, "/integrations/api-tokens", map[string]any{"name": "outro"}},
		{http.MethodPatch, "/integrations/api-tokens/" + tok.ID.String(), map[string]any{"name": "x"}},
		{http.MethodDelete, "/integrations/api-tokens/" + tok.ID.String(), nil},
	} {
		r := a.chamar(t, c.metodo, c.caminho, tok.Token, c.corpo)
		if r.Status != http.StatusForbidden {
			t.Errorf("%s %s com token de API: %d — %s", c.metodo, c.caminho, r.Status, r.Corpo)
		}
	}

	// Nem aparece no catálogo do agente.
	lista := a.ferramenta(t, tok.Token, "listar_operacoes", map[string]any{})
	for _, proibido := range []string{"/integrations/api-tokens", "/auth/login", "/stream", " /mcp "} {
		if strings.Contains(lista.Texto, proibido) {
			t.Errorf("catálogo do MCP expõe %s", proibido)
		}
	}
}

func TestTokenRevogadoVencidoOuDeUsuarioInativoRecebe401(t *testing.T) {
	a := subirAPI(t)
	a.garantirRecursosDoMCP(t)
	u := a.usuarioComTokens(t, "mcp_morte", tudoDe("integrations"))

	ping := func(token string) int {
		return a.chamarMCP(t, token, "ping", nil).Status
	}

	revogado := a.emitirToken(t, u.Token, map[string]any{"name": "revogado"})
	if s := ping(revogado.Token); s != http.StatusOK {
		t.Fatalf("token novo: %d", s)
	}
	if r := a.chamar(t, http.MethodDelete, "/integrations/api-tokens/"+revogado.ID.String(), u.Token, nil); r.Status != http.StatusNoContent {
		t.Fatalf("revogar: %d — %s", r.Status, r.Corpo)
	}
	if s := ping(revogado.Token); s != http.StatusUnauthorized {
		t.Errorf("token revogado: %d, esperado 401", s)
	}

	vencido := a.emitirToken(t, u.Token, map[string]any{"name": "vencido"})
	if _, err := a.pool.Exec(a.ctx, `
		UPDATE api_tokens SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day'
		 WHERE id = $1`, vencido.ID); err != nil {
		t.Fatalf("vencendo o token: %v", err)
	}
	if s := ping(vencido.Token); s != http.StatusUnauthorized {
		t.Errorf("token vencido: %d, esperado 401", s)
	}

	vivo := a.emitirToken(t, u.Token, map[string]any{"name": "do usuário desativado"})
	if _, err := a.pool.Exec(a.ctx, `UPDATE users SET active = false WHERE id = $1`, u.ID); err != nil {
		t.Fatalf("desativando: %v", err)
	}
	if s := ping(vivo.Token); s != http.StatusUnauthorized {
		t.Errorf("token de usuário desativado: %d, esperado 401", s)
	}

	if s := ping("whv_" + strings.Repeat("x", 43)); s != http.StatusUnauthorized {
		t.Errorf("token inventado: %d, esperado 401", s)
	}

	// O banco nunca guarda o texto puro.
	var vazou bool
	if err := a.pool.QueryRow(a.ctx,
		`SELECT EXISTS (SELECT 1 FROM api_tokens WHERE position($1 in prefix || encode(token_hash, 'escape')) > 0)`,
		vivo.Token).Scan(&vazou); err != nil {
		t.Fatalf("conferindo o texto puro: %v", err)
	}
	if vazou {
		t.Error("o texto puro do token está gravado no banco")
	}
}

// ─────────────────────────── 4. Token de outra pessoa ───────────────────────

func TestEmitirTokenParaOutroExigeTerTudoQueEleTem(t *testing.T) {
	a := subirAPI(t)
	a.garantirRecursosDoMCP(t)
	emissor := a.usuarioComTokens(t, "mcp_emissor", tudoDe("integrations"))
	alvo := a.usuarioComTokens(t, "mcp_alvo", tudoDe("contacts"))

	r := a.chamar(t, http.MethodPost, "/integrations/api-tokens", emissor.Token,
		map[string]any{"name": "identidade alheia", "user_id": alvo.ID})
	if r.Status != http.StatusForbidden || r.codigoDeErro(t) != "FORBIDDEN" {
		t.Fatalf("token para quem tem mais acesso: %d — %s", r.Status, r.Corpo)
	}

	// Quem tem tudo o que o alvo tem pode — e o token age como o ALVO.
	gestor := a.usuarioComTokens(t, "mcp_gestor", tudoDe("integrations", "contacts"))
	tok := a.emitirToken(t, gestor.Token, map[string]any{"name": "para o alvo", "user_id": alvo.ID})
	eu := a.ferramenta(t, tok.Token, "quem_sou_eu", map[string]any{})
	if !strings.Contains(eu.Texto, alvo.Email) {
		t.Fatalf("token emitido para o alvo não age como ele:\n%s", eu.Texto)
	}
}
