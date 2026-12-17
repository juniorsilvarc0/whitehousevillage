// Package mcp é o servidor MCP (Model Context Protocol) do gestor.
//
// # O que ele é
//
// Uma porta para agentes — o Claude Code de quem opera o gestor — fazerem
// pelo chat tudo o que o painel faz: cadastrar cliente, reservar, mover
// oportunidade, abrir ordem de manutenção. A pessoa emite um token na tela de
// integrações e roda UM comando:
//
//	claude mcp add --transport http whv-gestor https://<gestor>/api/v1/mcp \
//	  --header "Authorization: Bearer whv_…"
//
// # Como ele é feito
//
// Quatro ferramentas genéricas, e não uma por rota: `listar_operacoes`,
// `descrever_operacao`, `executar_operacao` e `quem_sou_eu`. O catálogo sai
// da tabela de rotas e a descrição sai do contrato — rota nova no gestor é
// ferramenta nova no MCP no mesmo deploy, sem uma linha aqui. E a execução
// passa pela API inteira de novo (despacho.go): permissão, validação,
// idempotência e auditoria são as do painel, não uma cópia.
//
// # Transporte
//
// Streamable HTTP (spec MCP 2025-03-26 em diante), na forma mais simples que
// a spec permite: POST com JSON-RPC, resposta `application/json`, sem sessão
// (`Mcp-Session-Id`) e sem stream SSE — nenhuma ferramenta aqui manda
// notificação ou progresso. GET responde 405, que é como a spec manda dizer
// "não ofereço stream" (o router cuida disso, ver router.go).
package mcp

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/httpx"
)

// VersoesSuportadas do protocolo, da mais nova para a mais velha. O servidor
// responde com a que o cliente pediu quando a conhece; senão, com a primeira.
var VersoesSuportadas = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Servidor é o handler de POST /mcp.
type Servidor struct {
	versao   string
	prefixo  string
	contrato *Contrato
	catalogo *Catalogo
	destino  http.Handler
}

// NovoServidor cria o servidor sem catálogo nem destino: os dois só existem
// depois de a tabela de rotas e o handler raiz estarem montados, e chegam por
// Configurar. Até lá, toda chamada responde erro interno — nunca chega a
// acontecer em produção, porque o router configura antes de servir.
func NovoServidor(versao, prefixo string, contrato []byte) *Servidor {
	return &Servidor{versao: versao, prefixo: prefixo, contrato: LerContrato(contrato)}
}

// Configurar entrega a tabela de rotas e o handler raiz da API. Chamado uma
// vez, antes de o servidor HTTP começar a aceitar conexões.
func (s *Servidor) Configurar(rotas []Rota, destino http.Handler) {
	s.catalogo = NovoCatalogo(rotas, s.contrato)
	s.destino = destino
}

// Catalogo expõe o catálogo para teste e diagnóstico.
func (s *Servidor) Catalogo() *Catalogo { return s.catalogo }

// ─────────────────────────── JSON-RPC ───────────────────────────────────────

type mensagem struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func (m mensagem) ehNotificacao() bool { return len(m.ID) == 0 }

type resposta struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *erroRPC        `json:"error,omitempty"`
}

type erroRPC struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

const (
	erroPedidoInvalido   = -32600
	erroMetodoInexistent = -32601
	erroParametros       = -32602
	erroInterno          = -32603
)

// ServeHTTP é o POST /mcp. A rota já passou pela autenticação (token whv_ ou
// sessão do painel): sem identidade, o pedido nem chega aqui.
func (s *Servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// O envelope passa pelo MESMO decodificador estrito da API: campo que o
	// JSON-RPC não tem é recusado, como em qualquer rota. Lote (array) não é
	// aceito — a spec o tirou em 2025-06-18, e nenhum cliente atual o manda.
	m, err := httpx.Decode[mensagem](r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out, ok := s.atender(r, m)
	if !ok {
		// Notificação (sem id): a spec manda 202 sem corpo.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	escreverJSON(w, http.StatusOK, out)
}

// atender processa uma mensagem. O segundo retorno é falso para notificação,
// que não tem resposta.
func (s *Servidor) atender(r *http.Request, m mensagem) (resposta, bool) {
	if m.JSONRPC != "2.0" || m.Method == "" {
		if m.ehNotificacao() {
			return resposta{}, false
		}
		return erroDeProtocolo(m.ID, erroPedidoInvalido, "pedido JSON-RPC 2.0 inválido"), true
	}
	if m.ehNotificacao() {
		// notifications/initialized, notifications/cancelled…: nada a fazer
		// num servidor sem estado.
		return resposta{}, false
	}
	if s.catalogo == nil || s.destino == nil {
		return erroDeProtocolo(m.ID, erroInterno, "servidor MCP não configurado"), true
	}

	switch m.Method {
	case "initialize":
		return ok(m.ID, s.inicializar(m.Params)), true
	case "ping":
		return ok(m.ID, struct{}{}), true
	case "tools/list":
		return ok(m.ID, listaDeFerramentas{Tools: definicoesDasFerramentas()}), true
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil || p.Name == "" {
			return erroDeProtocolo(m.ID, erroParametros, "tools/call exige name"), true
		}
		res, err := s.chamarFerramenta(r, p.Name, p.Arguments)
		if err != nil {
			return erroDeProtocolo(m.ID, erroParametros, err.Error()), true
		}
		return ok(m.ID, res), true
	case "resources/list":
		return ok(m.ID, listaDeRecursos{Resources: []struct{}{}}), true
	case "prompts/list":
		return ok(m.ID, listaDePrompts{Prompts: []struct{}{}}), true
	default:
		return erroDeProtocolo(m.ID, erroMetodoInexistent, "método não suportado: "+m.Method), true
	}
}

type resultadoInicializar struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    capacidades    `json:"capabilities"`
	ServerInfo      infoDoServidor `json:"serverInfo"`
	Instructions    string         `json:"instructions"`
}

type capacidades struct {
	Tools struct {
		ListChanged bool `json:"listChanged"`
	} `json:"tools"`
}

type infoDoServidor struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

type listaDeFerramentas struct {
	Tools []Ferramenta `json:"tools"`
}

type listaDeRecursos struct {
	Resources []struct{} `json:"resources"`
}

type listaDePrompts struct {
	Prompts []struct{} `json:"prompts"`
}

func (s *Servidor) inicializar(params json.RawMessage) resultadoInicializar {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)
	versao := VersoesSuportadas[0]
	for _, v := range VersoesSuportadas {
		if v == p.ProtocolVersion {
			versao = v
			break
		}
	}
	return resultadoInicializar{
		ProtocolVersion: versao,
		ServerInfo:      infoDoServidor{Name: "whv-gestor", Title: "White House Village — Gestor", Version: s.versao},
		Instructions:    Instrucoes,
	}
}

func ok(id json.RawMessage, result any) resposta {
	return resposta{JSONRPC: "2.0", ID: id, Result: result}
}

func erroDeProtocolo(id json.RawMessage, codigo int, msg string) resposta {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return resposta{JSONRPC: "2.0", ID: id, Error: &erroRPC{Code: codigo, Message: msg}}
}

func escreverJSON(w http.ResponseWriter, status int, corpo any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(corpo); err != nil {
		slog.Warn("mcp: falha ao escrever resposta", "err", err)
	}
}

// Ator devolve o id do usuário da requisição, para log.
func ator(r *http.Request) string { return httpx.Ator(r.Context()) }
