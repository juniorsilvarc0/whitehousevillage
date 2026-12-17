package mcp

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/auth"
)

// Instrucoes vão no `initialize` e o cliente as entrega ao modelo. É o
// "leia antes de mexer" do gestor, no vocabulário do contrato.
const Instrucoes = `Você está conectado ao gestor da White House Village (temporada e eventos): reservas, calendário, tarifário, orçamentos, contatos (clientes), CRM, inventário, manutenção, agenda, site e usuários. Tudo o que o painel faz, você faz por aqui — com as permissões do usuário dono do token.

Como trabalhar:
1. quem_sou_eu — veja quem você é e o que pode (o token pode ser só leitura).
2. listar_operacoes — ache a operação (filtre por "busca" ou "tag").
3. descrever_operacao — leia parâmetros e corpo ANTES de criar ou editar.
4. executar_operacao — chame. Erros vêm como {"error":{code,message,details}}; leia details e corrija.

Regras do contrato:
- Dinheiro é inteiro em CENTAVOS (campos *_cents): R$ 1.250,00 = 125000.
- Datas de estadia são YYYY-MM-DD, intervalo [check_in, check_out): a noite do check_out não conta. Instantes são ISO-8601 com fuso; o fuso da casa é America/Fortaleza.
- Campo desconhecido no corpo é erro 422 — use só os nomes do contrato.
- PATCH: campo ausente não muda; campo com null limpa.
- POST que cria reserva ou dinheiro exige idempotency_key: gere um uuid e REUSE o mesmo se repetir a chamada, para não duplicar.
- Listas são paginadas (page, per_page até 100) e devolvem {data, meta}.
- 409 DATE_CONFLICT é data ocupada: não repita, escolha outra data ou unidade.
- Antes de excluir ou cancelar algo, confirme com a pessoa.`

// Ferramenta é a definição que vai no tools/list.
type Ferramenta struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations anotacoes       `json:"annotations"`
}

type anotacoes struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

const (
	ferramentaQuemSouEu  = "quem_sou_eu"
	ferramentaListar     = "listar_operacoes"
	ferramentaDescrever  = "descrever_operacao"
	ferramentaExecutar   = "executar_operacao"
	esquemaMetodoCaminho = `"metodo": {"type": "string", "enum": ["GET", "POST", "PUT", "PATCH", "DELETE"], "description": "Verbo HTTP."},
		"caminho": {"type": "string", "description": "Caminho da operação SEM o prefixo /api/v1, como sai em listar_operacoes. Aceita o molde (/reservations/{id}) ou o concreto (/reservations/0b1c…)."}`
)

func definicoesDasFerramentas() []Ferramenta {
	leitura := anotacoes{ReadOnlyHint: true, IdempotentHint: true}
	return []Ferramenta{
		{
			Name:        ferramentaQuemSouEu,
			Title:       "Quem sou eu no gestor",
			Description: "Mostra o usuário dono do token, o perfil, se o token é só leitura e a matriz de permissões (recurso → ações e escopo all/own).",
			InputSchema: json.RawMessage(`{"type": "object", "properties": {}, "additionalProperties": false}`),
			Annotations: leitura,
		},
		{
			Name:  ferramentaListar,
			Title: "Listar operações do gestor",
			Description: "Lista as operações disponíveis (verbo, caminho, resumo, permissão exigida e se você a tem), agrupadas por área. " +
				"Use para descobrir como cadastrar, consultar, editar ou excluir qualquer coisa.",
			InputSchema: json.RawMessage(`{"type": "object", "properties": {
				"busca": {"type": "string", "description": "Trecho do caminho, do resumo ou da área (ex.: reserva, contato, tarifa)."},
				"tag": {"type": "string", "description": "Área exata (ex.: Reservas, Contatos, CRM)."},
				"apenas_permitidas": {"type": "boolean", "description": "Esconde o que o seu usuário não pode fazer."}
			}, "additionalProperties": false}`),
			Annotations: leitura,
		},
		{
			Name:  ferramentaDescrever,
			Title: "Descrever operação",
			Description: "Devolve o contrato OpenAPI da operação — parâmetros, corpo aceito, campos obrigatórios, respostas e erros — " +
				"com os schemas citados. Leia antes de criar ou editar.",
			InputSchema: json.RawMessage(`{"type": "object", "properties": {` + esquemaMetodoCaminho + `},
				"required": ["metodo", "caminho"], "additionalProperties": false}`),
			Annotations: leitura,
		},
		{
			Name:  ferramentaExecutar,
			Title: "Executar operação",
			Description: "Chama uma operação da API do gestor com as permissões do seu usuário e devolve status e corpo. " +
				"Cria, consulta, edita e exclui de verdade: confirme com a pessoa antes de excluir ou cancelar.",
			InputSchema: json.RawMessage(`{"type": "object", "properties": {` + esquemaMetodoCaminho + `,
				"query": {"type": "object", "description": "Parâmetros de query (filtros, page, per_page). Valores string, número, booleano ou lista.",
					"additionalProperties": {"type": ["string", "number", "boolean", "array"], "items": {"type": ["string", "number", "boolean"]}}},
				"corpo": {"type": ["object", "array"], "description": "Corpo JSON do POST/PUT/PATCH, exatamente como o contrato descreve."},
				"idempotency_key": {"type": "string", "description": "Chave de idempotência (uuid). Obrigatória em POST que cria reserva ou dinheiro; reuse a mesma ao repetir. Se omitida num POST, uma é gerada e informada na resposta."}
			}, "required": ["metodo", "caminho"], "additionalProperties": false}`),
			Annotations: anotacoes{DestructiveHint: true},
		},
	}
}

// resultadoDaFerramenta é o CallToolResult do MCP.
type resultadoDaFerramenta struct {
	Content []conteudo `json:"content"`
	IsError bool       `json:"isError"`
}

type conteudo struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func texto(t string) resultadoDaFerramenta {
	return resultadoDaFerramenta{Content: []conteudo{{Type: "text", Text: t}}}
}

func falha(t string) resultadoDaFerramenta {
	r := texto(t)
	r.IsError = true
	return r
}

// chamarFerramenta devolve erro só para pedido malformado (nome ou argumento
// que não existe) — erro de protocolo. Erro da API é resultado com isError:
// o modelo precisa lê-lo para corrigir a chamada.
func (s *Servidor) chamarFerramenta(r *http.Request, nome string, args json.RawMessage) (resultadoDaFerramenta, error) {
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	decodificar := func(alvo any) error {
		dec := json.NewDecoder(strings.NewReader(string(args)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(alvo); err != nil {
			return fmt.Errorf("argumentos inválidos para %s: %v", nome, err)
		}
		return nil
	}

	switch nome {
	case ferramentaQuemSouEu:
		return s.quemSouEu(r), nil

	case ferramentaListar:
		var a struct {
			Busca            string `json:"busca"`
			Tag              string `json:"tag"`
			ApenasPermitidas bool   `json:"apenas_permitidas"`
		}
		if err := decodificar(&a); err != nil {
			return resultadoDaFerramenta{}, err
		}
		return s.listar(r, a.Busca, a.Tag, a.ApenasPermitidas), nil

	case ferramentaDescrever:
		var a struct {
			Metodo  string `json:"metodo"`
			Caminho string `json:"caminho"`
		}
		if err := decodificar(&a); err != nil {
			return resultadoDaFerramenta{}, err
		}
		op, ok := s.catalogo.Encontrar(a.Metodo, normalizarCaminho(a.Caminho))
		if !ok {
			return falha(naoEncontrada(a.Metodo, a.Caminho)), nil
		}
		desc, _ := s.contrato.Descrever(op.Metodo, op.Path)
		if desc == "" {
			desc = op.Metodo + " " + op.Path + ": sem descrição no contrato."
		}
		return texto(desc), nil

	case ferramentaExecutar:
		var a struct {
			Metodo         string                     `json:"metodo"`
			Caminho        string                     `json:"caminho"`
			Query          map[string]json.RawMessage `json:"query"`
			Corpo          json.RawMessage            `json:"corpo"`
			IdempotencyKey string                     `json:"idempotency_key"`
		}
		if err := decodificar(&a); err != nil {
			return resultadoDaFerramenta{}, err
		}
		return s.executar(r, a.Metodo, a.Caminho, a.Query, a.Corpo, a.IdempotencyKey), nil

	default:
		return resultadoDaFerramenta{}, fmt.Errorf("ferramenta desconhecida: %s", nome)
	}
}

func naoEncontrada(metodo, caminho string) string {
	return fmt.Sprintf("Nenhuma operação %s %s. Use listar_operacoes para ver os caminhos (sem o prefixo /api/v1).",
		strings.ToUpper(metodo), caminho)
}

// normalizarCaminho aceita o caminho com ou sem /api/v1 e sem barra final.
func normalizarCaminho(c string) string {
	c = strings.TrimSpace(c)
	c = strings.TrimPrefix(c, "/api/v1")
	if !strings.HasPrefix(c, "/") {
		c = "/" + c
	}
	if len(c) > 1 {
		c = strings.TrimRight(c, "/")
	}
	return c
}

func (s *Servidor) quemSouEu(r *http.Request) resultadoDaFerramenta {
	u, ok := auth.UserFrom(r.Context())
	if !ok {
		return falha("sem identidade na requisição")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Usuário: %s <%s>\nPerfil: %s (%s)\n", u.Nome, u.Email, u.RoleName, u.RoleCode)
	switch {
	case u.TokenDeAPI == uuid.Nil:
		b.WriteString("Credencial: sessão do painel\n")
	case u.SomenteLeitura:
		b.WriteString("Credencial: token de API SÓ LEITURA — criar, editar e excluir serão recusados (403)\n")
	default:
		b.WriteString("Credencial: token de API (leitura e escrita)\n")
	}

	porRecurso := map[string][]string{}
	for _, p := range u.Permissoes.Lista() {
		porRecurso[p.Resource] = append(porRecurso[p.Resource], p.Action+"("+p.Scope+")")
	}
	recursos := make([]string, 0, len(porRecurso))
	for k := range porRecurso {
		recursos = append(recursos, k)
	}
	sort.Strings(recursos)
	b.WriteString("\nPermissões (recurso: ações — escopo own = só os registros que são seus):\n")
	if len(recursos) == 0 {
		b.WriteString("  nenhuma\n")
	}
	for _, k := range recursos {
		acoes := porRecurso[k]
		sort.Slice(acoes, func(i, j int) bool { return ordemDaAcao(acoes[i]) < ordemDaAcao(acoes[j]) })
		fmt.Fprintf(&b, "  %s: %s\n", k, strings.Join(acoes, ", "))
	}
	return texto(b.String())
}

func ordemDaAcao(a string) int {
	for i, acao := range auth.AcoesValidas {
		if strings.HasPrefix(a, acao+"(") {
			return i
		}
	}
	return len(auth.AcoesValidas)
}

func (s *Servidor) listar(r *http.Request, busca, tag string, apenasPermitidas bool) resultadoDaFerramenta {
	u, _ := auth.UserFrom(r.Context())
	busca = strings.ToLower(strings.TrimSpace(busca))
	tag = strings.TrimSpace(tag)

	var b strings.Builder
	tagAtual, total := "", 0
	for _, op := range s.catalogo.Todas() {
		pode := u != nil && (op.Recurso == "" || u.Permissoes.Pode(op.Recurso, op.Acao))
		if apenasPermitidas && !pode {
			continue
		}
		if tag != "" && !temTag(op.Tags, tag) {
			continue
		}
		if busca != "" && !strings.Contains(strings.ToLower(op.Path+" "+op.Resumo+" "+strings.Join(op.Tags, " ")), busca) {
			continue
		}
		if op.Tags[0] != tagAtual {
			tagAtual = op.Tags[0]
			b.WriteString("\n## " + tagAtual + "\n")
		}
		marca := ""
		if op.Recurso != "" {
			marca = " [" + op.Recurso + ":" + op.Acao
			if !pode {
				marca += " — você NÃO tem"
			}
			marca += "]"
		}
		fmt.Fprintf(&b, "%-6s %s — %s%s\n", op.Metodo, op.Path, op.Resumo, marca)
		total++
	}
	if total == 0 {
		return texto("Nenhuma operação com esse filtro. Tente uma busca mais curta ou sem filtro.")
	}
	return texto(fmt.Sprintf("%d operações (caminhos sem o prefixo /api/v1):\n%s", total, b.String()))
}

func temTag(tags []string, alvo string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, alvo) {
			return true
		}
	}
	return false
}

func (s *Servidor) executar(r *http.Request, metodo, caminho string, query map[string]json.RawMessage,
	corpo json.RawMessage, chave string,
) resultadoDaFerramenta {
	metodo = strings.ToUpper(strings.TrimSpace(metodo))
	caminho = normalizarCaminho(caminho)
	if strings.ContainsAny(caminho, "?#{}") || strings.Contains(caminho, "..") {
		return falha("caminho inválido: preencha os {parâmetros} com valores e passe filtros em query, não no caminho")
	}
	if _, ok := s.catalogo.Encontrar(metodo, caminho); !ok {
		return falha(naoEncontrada(metodo, caminho))
	}

	valores, err := paraQuery(query)
	if err != nil {
		return falha(err.Error())
	}
	if string(corpo) == "null" {
		corpo = nil
	}
	if len(corpo) > 0 && (metodo == http.MethodGet || metodo == http.MethodDelete) {
		return falha(metodo + " não leva corpo: use query")
	}

	aviso := ""
	if metodo == http.MethodPost && strings.TrimSpace(chave) == "" {
		chave = uuid.NewString()
		aviso = "\n(idempotency_key gerada: " + chave + " — reuse-a se repetir esta mesma chamada)"
	}

	resp, err := Executar(r.Context(), s.destino, s.prefixo, r, Pedido{
		Metodo: metodo, Caminho: caminho, Query: valores, Corpo: corpo, IdempotencyKey: chave,
	})
	if err != nil {
		return falha("não consegui montar a chamada: " + err.Error())
	}
	slog.InfoContext(r.Context(), "mcp: operação executada",
		"metodo", metodo, "caminho", caminho, "status", resp.Status, "ator", ator(r))

	saida := resp.Texto() + aviso
	if resp.Status >= 400 {
		return falha(saida)
	}
	return texto(saida)
}

// paraQuery converte os valores JSON em url.Values. Objeto aninhado não tem
// representação em query string, e é recusado em vez de achatado em silêncio.
func paraQuery(q map[string]json.RawMessage) (url.Values, error) {
	out := url.Values{}
	for chave, bruto := range q {
		var lista []json.RawMessage
		if err := json.Unmarshal(bruto, &lista); err == nil {
			for _, item := range lista {
				v, err := escalar(item)
				if err != nil {
					return nil, fmt.Errorf("query %q: %v", chave, err)
				}
				out.Add(chave, v)
			}
			continue
		}
		if string(bruto) == "null" {
			continue
		}
		v, err := escalar(bruto)
		if err != nil {
			return nil, fmt.Errorf("query %q: %v", chave, err)
		}
		out.Set(chave, v)
	}
	return out, nil
}

func escalar(bruto json.RawMessage) (string, error) {
	var s string
	if err := json.Unmarshal(bruto, &s); err == nil {
		return s, nil
	}
	t := strings.TrimSpace(string(bruto))
	if t == "true" || t == "false" {
		return t, nil
	}
	var n json.Number
	if err := json.Unmarshal(bruto, &n); err == nil {
		return n.String(), nil
	}
	return "", fmt.Errorf("valor deve ser string, número ou booleano")
}
