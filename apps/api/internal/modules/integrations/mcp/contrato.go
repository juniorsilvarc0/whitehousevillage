package mcp

import (
	"regexp"
	"sort"
	"strings"
)

// Leitura do contrato (openapi.yaml) para o agente.
//
// O agente precisa de duas coisas que a tabela de rotas não tem: o que cada
// operação faz (summary, tags) e o formato do corpo e dos parâmetros. Ambas
// estão no contrato. A leitura é por INDENTAÇÃO, como a do teste de contrato
// (internal/router/contract_test.go): dois espaços para o path, quatro para o
// verbo, quatro para o nome de um componente. O formato é estável, e um
// parser de YAML seria dependência nova para entregar ao agente... YAML — que
// ele lê melhor do que qualquer reformatação nossa.

var (
	reLinhaDePath     = regexp.MustCompile(`^  (/\S*):\s*$`)
	reLinhaDeVerbo    = regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`)
	reSecaoComponente = regexp.MustCompile(`^  ([A-Za-z]+):\s*$`)
	reNomeComponente  = regexp.MustCompile(`^    ([A-Za-z0-9_.-]+):\s*$`)
	reResumo          = regexp.MustCompile(`^      summary:\s*(.+?)\s*$`)
	reTags            = regexp.MustCompile(`^      tags:\s*\[(.*)\]\s*$`)
	reReferencia      = regexp.MustCompile(`#/components/([A-Za-z]+)/([A-Za-z0-9_.-]+)`)
)

// Contrato é o openapi.yaml indexado para consulta.
type Contrato struct {
	// operacoes: "GET /reservations" → bloco YAML da operação.
	operacoes map[string]string
	// doPath: "/reservations/{id}" → linhas de nível de path que não são verbo
	// (parameters comuns a todos os verbos).
	doPath map[string]string
	// componentes: "schemas/Reserva" → bloco YAML.
	componentes map[string]string
}

// LerContrato indexa o documento. Documento vazio dá contrato vazio — o
// servidor continua de pé, só sem descrições.
func LerContrato(doc []byte) *Contrato {
	c := &Contrato{operacoes: map[string]string{}, doPath: map[string]string{}, componentes: map[string]string{}}
	linhas := strings.Split(string(doc), "\n")

	secao := ""        // "paths" | "components"
	subsecao := ""     // em components: schemas, responses, parameters…
	path := ""         // path corrente
	chave := ""        // chave do bloco corrente em c.operacoes / c.componentes
	destino := ""      // "op" | "comp" | "path" | ""
	var bloco []string // linhas do bloco corrente

	fechar := func() {
		if chave == "" {
			bloco = nil
			return
		}
		texto := strings.TrimRight(strings.Join(bloco, "\n"), "\n ")
		switch destino {
		case "op":
			c.operacoes[chave] = texto
		case "comp":
			c.componentes[chave] = texto
		case "path":
			if strings.TrimSpace(texto) != "" {
				c.doPath[chave] += texto + "\n"
			}
		}
		chave, destino, bloco = "", "", nil
	}

	for _, linha := range linhas {
		if linha != "" && linha[0] != ' ' && linha[0] != '#' {
			fechar()
			switch {
			case strings.HasPrefix(linha, "paths:"):
				secao = "paths"
			case strings.HasPrefix(linha, "components:"):
				secao = "components"
			default:
				secao = ""
			}
			continue
		}

		switch secao {
		case "paths":
			if m := reLinhaDePath.FindStringSubmatch(linha); m != nil {
				fechar()
				path = m[1]
				continue
			}
			if m := reLinhaDeVerbo.FindStringSubmatch(linha); m != nil && path != "" {
				fechar()
				chave, destino = strings.ToUpper(m[1])+" "+path, "op"
				bloco = []string{linha}
				continue
			}
			if indentacao(linha) == 4 && path != "" {
				// Chave de nível de path que não é verbo (parameters, summary).
				fechar()
				chave, destino = path, "path"
				bloco = []string{linha}
				continue
			}
		case "components":
			if m := reSecaoComponente.FindStringSubmatch(linha); m != nil {
				fechar()
				subsecao = m[1]
				continue
			}
			if m := reNomeComponente.FindStringSubmatch(linha); m != nil && subsecao != "" {
				fechar()
				chave, destino = subsecao+"/"+m[1], "comp"
				bloco = []string{linha}
				continue
			}
		}
		if chave != "" {
			bloco = append(bloco, linha)
		}
	}
	fechar()
	return c
}

func indentacao(linha string) int {
	if strings.TrimSpace(linha) == "" {
		return -1
	}
	return len(linha) - len(strings.TrimLeft(linha, " "))
}

// Resumo devolve summary e tags da operação.
func (c *Contrato) Resumo(metodo, path string) (resumo string, tags []string) {
	bloco := c.operacoes[metodo+" "+path]
	for _, linha := range strings.Split(bloco, "\n") {
		if m := reResumo.FindStringSubmatch(linha); m != nil && resumo == "" {
			resumo = strings.Trim(m[1], `"'`)
		}
		if m := reTags.FindStringSubmatch(linha); m != nil && tags == nil {
			for _, t := range strings.Split(m[1], ",") {
				if t = strings.Trim(strings.TrimSpace(t), `"'`); t != "" {
					tags = append(tags, t)
				}
			}
		}
	}
	return resumo, tags
}

// AceitaSoArquivo diz se a operação só recebe upload multipart — que o agente
// não tem como enviar por JSON.
func (c *Contrato) AceitaSoArquivo(metodo, path string) bool {
	bloco := c.operacoes[metodo+" "+path]
	return strings.Contains(bloco, "multipart/form-data") && !strings.Contains(bloco, "application/json:\n            schema")
}

// limiteDaDescricao corta a descrição de uma operação. A maior do contrato,
// com os componentes que ela cita, passa disso — e o agente aproveita mais
// uma descrição cortada com aviso do que uma resposta recusada pelo cliente.
const limiteDaDescricao = 90_000

// Descrever devolve o bloco da operação e, em seguida, os componentes que ela
// cita, transitivamente, até o limite.
func (c *Contrato) Descrever(metodo, path string) (string, bool) {
	bloco, ok := c.operacoes[metodo+" "+path]
	if !ok {
		return "", false
	}

	var b strings.Builder
	b.WriteString("# " + metodo + " " + path + "\n\n```yaml\n")
	if extra := c.doPath[path]; extra != "" {
		b.WriteString("# comum a todos os verbos deste path:\n" + extra)
	}
	b.WriteString(bloco + "\n```\n")

	vistos := map[string]bool{}
	fila := referencias(bloco + c.doPath[path])
	var citados []string
	for len(fila) > 0 {
		ref := fila[0]
		fila = fila[1:]
		if vistos[ref] {
			continue
		}
		vistos[ref] = true
		comp, ok := c.componentes[ref]
		if !ok {
			continue
		}
		citados = append(citados, ref)
		fila = append(fila, referencias(comp)...)
	}
	sort.Strings(citados)

	if len(citados) > 0 {
		b.WriteString("\n## Componentes citados (#/components/…)\n\n```yaml\n")
		for _, ref := range citados {
			trecho := "# " + ref + "\n" + c.componentes[ref] + "\n"
			if b.Len()+len(trecho) > limiteDaDescricao {
				b.WriteString("# … componentes restantes omitidos por tamanho: " +
					strings.Join(restantes(citados, ref), ", ") + "\n")
				break
			}
			b.WriteString(trecho)
		}
		b.WriteString("```\n")
	}
	return b.String(), true
}

func referencias(texto string) []string {
	var out []string
	for _, m := range reReferencia.FindAllStringSubmatch(texto, -1) {
		out = append(out, m[1]+"/"+m[2])
	}
	return out
}

func restantes(todos []string, aPartirDe string) []string {
	for i, r := range todos {
		if r == aPartirDe {
			return todos[i:]
		}
	}
	return nil
}
