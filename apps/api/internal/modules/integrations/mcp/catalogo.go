package mcp

import (
	"regexp"
	"sort"
	"strings"
)

// Rota é o que o MCP precisa saber de uma linha da tabela de rotas
// (internal/router/routes.go). O router converte; este pacote não importa o
// router para não fechar ciclo (o router monta o MCP).
type Rota struct {
	Metodo  string
	Path    string
	Publica bool
	NaRaiz  bool
	// Recurso e Acao vazios: rota autenticada sem célula da matriz (/auth/me).
	Recurso string
	Acao    string
}

// Operacao é uma rota exposta ao agente.
type Operacao struct {
	Metodo  string
	Path    string
	Resumo  string
	Tags    []string
	Recurso string
	Acao    string

	padrao  *regexp.Regexp
	nParams int
}

// Catalogo é o conjunto de operações que o agente enxerga, na ordem de tag e
// path em que a lista sai.
type Catalogo struct {
	ops []Operacao
}

// pathsFora são as rotas autenticadas que NÃO viram ferramenta, e o porquê.
var pathsFora = map[string]string{
	"/stream": "SSE: fica aberta indefinidamente, não é uma chamada",
	"/mcp":    "é a própria porta do MCP",
}

// prefixosFora seguem a mesma regra por prefixo.
var prefixosFora = []struct{ prefixo, motivo string }{
	{"/auth/", "sessão do painel: o agente se autentica pelo token, não por login"},
	{"/integrations/api-tokens", "token não emite nem revoga token (a API recusaria com 403)"},
}

// NovoCatalogo filtra a tabela e casa cada rota com o contrato.
func NovoCatalogo(rotas []Rota, contrato *Contrato) *Catalogo {
	c := &Catalogo{}
	for _, r := range rotas {
		if !exposta(r, contrato) {
			continue
		}
		resumo, tags := contrato.Resumo(r.Metodo, r.Path)
		if len(tags) == 0 {
			tags = []string{"Outros"}
		}
		padrao, n := compilarPadrao(r.Path)
		c.ops = append(c.ops, Operacao{
			Metodo: r.Metodo, Path: r.Path, Resumo: resumo, Tags: tags,
			Recurso: r.Recurso, Acao: r.Acao, padrao: padrao, nParams: n,
		})
	}
	sort.SliceStable(c.ops, func(i, j int) bool {
		a, b := c.ops[i], c.ops[j]
		if a.Tags[0] != b.Tags[0] {
			return a.Tags[0] < b.Tags[0]
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return ordemDoVerbo(a.Metodo) < ordemDoVerbo(b.Metodo)
	})
	return c
}

func exposta(r Rota, contrato *Contrato) bool {
	if r.Publica || r.NaRaiz {
		// Rota pública é do site de vendas e não precisa de token; o gestor
		// tem a versão interna de tudo que ela faz.
		return false
	}
	if r.Metodo == "GET" && r.Path == "/auth/me" {
		return true
	}
	if _, fora := pathsFora[r.Path]; fora {
		return false
	}
	for _, p := range prefixosFora {
		if strings.HasPrefix(r.Path, p.prefixo) {
			return false
		}
	}
	return !contrato.AceitaSoArquivo(r.Metodo, r.Path)
}

func ordemDoVerbo(m string) int {
	return strings.Index("GET POST PUT PATCH DELETE", m)
}

var reParametro = regexp.MustCompile(`\{[^/{}]+\}`)

// compilarPadrao transforma `/reservations/{id}/cancel` em uma regex que casa
// o caminho concreto. Devolve também quantos parâmetros o path tem, para o
// caminho estático vencer o paramétrico (`/roles/resources` antes de
// `/roles/{id}`), como no chi.
func compilarPadrao(path string) (*regexp.Regexp, int) {
	var b strings.Builder
	b.WriteString("^")
	ultimo := 0
	locs := reParametro.FindAllStringIndex(path, -1)
	for _, l := range locs {
		b.WriteString(regexp.QuoteMeta(path[ultimo:l[0]]))
		b.WriteString(`[^/]+`)
		ultimo = l[1]
	}
	b.WriteString(regexp.QuoteMeta(path[ultimo:]))
	b.WriteString("$")
	return regexp.MustCompile(b.String()), len(locs)
}

// Encontrar acha a operação para um método e um caminho — concreto
// (`/reservations/0b1…`) ou o próprio molde (`/reservations/{id}`).
func (c *Catalogo) Encontrar(metodo, caminho string) (Operacao, bool) {
	metodo = strings.ToUpper(strings.TrimSpace(metodo))
	var melhor *Operacao
	for i := range c.ops {
		op := &c.ops[i]
		if op.Metodo != metodo {
			continue
		}
		if op.Path != caminho && !op.padrao.MatchString(caminho) {
			continue
		}
		if op.Path == caminho {
			return *op, true
		}
		if melhor == nil || op.nParams < melhor.nParams {
			melhor = op
		}
	}
	if melhor == nil {
		return Operacao{}, false
	}
	return *melhor, true
}

// Todas devolve as operações na ordem de exibição.
func (c *Catalogo) Todas() []Operacao { return c.ops }
