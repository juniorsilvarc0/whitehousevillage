package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/platform/httpx"
)

// Despacho em processo.
//
// A ferramenta `executar_operacao` NÃO reimplementa nada: monta um pedido HTTP
// e o entrega ao MESMO handler raiz da API, com o MESMO cabeçalho
// Authorization que chegou ao /mcp. O pedido passa pela cadeia inteira de
// novo — request id, IP real, auditoria, autenticação, célula da matriz,
// decodificação estrita, idempotência —, e é isso que garante que o agente
// nunca faz nada que o usuário do token não faria no painel. Um atalho que
// chamasse o service direto teria de repetir cada uma dessas barreiras, e a
// primeira esquecida seria a brecha.

// tetoDaResposta é quanto do corpo volta ao agente. Lista grande deve ser
// paginada (`per_page`), e o aviso de corte diz isso.
const tetoDaResposta = 60_000

// cabecalhosRepassados são os do pedido original que o pedido interno herda:
// a credencial e o que identifica a origem para a trilha e os limitadores.
var cabecalhosRepassados = []string{
	"Authorization", "X-Forwarded-For", "X-Real-Ip", "X-Forwarded-Proto", "X-Forwarded-Host",
}

// Pedido é a chamada que o agente quer fazer.
type Pedido struct {
	Metodo         string
	Caminho        string
	Query          url.Values
	Corpo          json.RawMessage
	IdempotencyKey string
}

// Resposta é o que volta do handler da API.
type Resposta struct {
	Status      int
	ContentType string
	Location    string
	Corpo       []byte
	// Total é o tamanho real do corpo, mesmo quando o gravador cortou.
	Total int
}

// Executar entrega o pedido ao handler raiz.
func Executar(ctx context.Context, destino http.Handler, prefixo string, original *http.Request, p Pedido) (Resposta, error) {
	alvo := url.URL{Path: prefixo + p.Caminho, RawQuery: p.Query.Encode()}

	var corpo *bytes.Reader
	if len(p.Corpo) > 0 {
		corpo = bytes.NewReader(p.Corpo)
	} else {
		corpo = bytes.NewReader(nil)
	}
	// O contexto do /mcp carrega o roteamento do chi daquele pedido; herdado,
	// o chi trataria o pedido interno como sub-rota do /mcp e responderia 404
	// a tudo. Zerado, o pedido interno é roteado do zero, como um de fora.
	// O resto (prazo, cancelamento) continua valendo.
	ctx = context.WithValue(ctx, chi.RouteCtxKey, (*chi.Context)(nil))
	req, err := http.NewRequestWithContext(ctx, p.Metodo, alvo.String(), corpo)
	if err != nil {
		return Resposta{}, err
	}
	req.RemoteAddr = original.RemoteAddr
	req.Host = original.Host
	for _, h := range cabecalhosRepassados {
		if v := original.Header.Values(h); len(v) > 0 {
			req.Header[http.CanonicalHeaderKey(h)] = append([]string(nil), v...)
		}
	}
	// O pedido interno leva o request id do /mcp: a linha de auditoria da
	// escrita e o log da chamada MCP se encontram pelo mesmo id.
	if id := httpx.RequestIDDoContexto(original.Context()); id != "" {
		req.Header.Set(httpx.HeaderRequestID, id)
	}
	req.Header.Set("User-Agent", strings.TrimSpace(original.UserAgent()+" whv-mcp"))
	req.Header.Set("Accept", "application/json")
	if len(p.Corpo) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if p.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", p.IdempotencyKey)
	}

	gravador := &gravador{cabecalho: http.Header{}, status: http.StatusOK}
	destino.ServeHTTP(gravador, req)

	return Resposta{
		Status:      gravador.status,
		ContentType: gravador.cabecalho.Get("Content-Type"),
		Location:    gravador.cabecalho.Get("Location"),
		Corpo:       gravador.corpo.Bytes(),
		Total:       gravador.total,
	}, nil
}

// gravador é um http.ResponseWriter em memória, com teto: um relatório em PDF
// de 40 MB não pode ir parar inteiro na memória para depois ser descartado.
type gravador struct {
	cabecalho http.Header
	status    int
	escrito   bool
	corpo     bytes.Buffer
	total     int
}

const tetoDoGravador = 4 << 20

func (g *gravador) Header() http.Header { return g.cabecalho }

func (g *gravador) WriteHeader(status int) {
	if !g.escrito {
		g.status, g.escrito = status, true
	}
}

func (g *gravador) Write(b []byte) (int, error) {
	g.WriteHeader(http.StatusOK)
	g.total += len(b)
	if sobra := tetoDoGravador - g.corpo.Len(); sobra > 0 {
		if len(b) > sobra {
			g.corpo.Write(b[:sobra])
		} else {
			g.corpo.Write(b)
		}
	}
	return len(b), nil
}

// Flush existe para quem testa http.Flusher; não há para onde descarregar.
func (g *gravador) Flush() {}

// Texto formata a resposta para o agente: status, Location e o JSON indentado,
// ou um aviso quando o corpo não é JSON (PDF, foto).
func (r Resposta) Texto() string {
	var b strings.Builder
	fmt.Fprintf(&b, "HTTP %d %s\n", r.Status, http.StatusText(r.Status))
	if r.Location != "" {
		b.WriteString("Location: " + r.Location + "\n")
	}
	if len(r.Corpo) == 0 {
		return b.String()
	}
	b.WriteString("\n")

	if !strings.Contains(r.ContentType, "json") {
		b.WriteString("Corpo não exibido: " + r.ContentType + ", " + strconv.Itoa(r.Total) +
			" bytes. Arquivos (PDF, fotos) se baixam pelo painel.\n")
		return b.String()
	}

	var indentado bytes.Buffer
	if err := json.Indent(&indentado, r.Corpo, "", "  "); err != nil {
		indentado.Reset()
		indentado.Write(r.Corpo)
	}
	saida := indentado.String()
	if len(saida) > tetoDaResposta {
		saida = saida[:tetoDaResposta] + fmt.Sprintf(
			"\n… [resposta cortada em %d de %d caracteres — pagine com page/per_page ou filtre]", tetoDaResposta, len(saida))
	}
	b.WriteString(saida)
	return b.String()
}
